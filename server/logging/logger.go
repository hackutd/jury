package logging

import (
	"context"
	"fmt"
	"io"
	"os"
	"server/database"
	"server/models"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

type logSink interface {
	write(string) error
}

type mongoLogSink struct {
	db *mongo.Database
}

type Logger struct {
	Mutex  sync.Mutex
	Memory []string

	sink        logSink
	queue       chan string
	wg          sync.WaitGroup
	closed      bool
	errOut      io.Writer
	errMu       sync.Mutex
	memoryLimit int
	memoryHead  int
}

type LogType int

const (
	System LogType = iota
	Admin
	Judge
)

const (
	DbLogLimit     = 10000
	MemoryLogLimit = 10000
	LogQueueSize   = 1024
)

func NewLogger(db *mongo.Database) (*Logger, error) {
	// Get all logs from the db
	dbLogs, err := GetAllDbLogs(db)
	if err != nil {
		return nil, err
	}

	// Create a new logger and add all logs from the database
	memory := []string{}
	for _, log := range dbLogs {
		memory = append(memory, log.Entries...)
	}
	if len(memory) > MemoryLogLimit {
		memory = memory[len(memory)-MemoryLogLimit:]
	}

	logger := &Logger{
		Mutex:       sync.Mutex{},
		Memory:      memory,
		sink:        &mongoLogSink{db: db},
		errOut:      os.Stderr,
		memoryLimit: MemoryLogLimit,
	}
	logger.startWriter()
	return logger, nil
}

func newLoggerWithSink(sink logSink, errOut io.Writer) *Logger {
	logger := &Logger{
		sink:   sink,
		errOut: errOut,
	}
	logger.startWriter()
	return logger
}

func (l *Logger) startWriter() {
	if l.sink == nil {
		return
	}
	if l.queue == nil {
		l.queue = make(chan string, LogQueueSize)
	}
	if l.errOut == nil {
		l.errOut = os.Stderr
	}
	l.wg.Add(1)
	go func() {
		defer l.wg.Done()
		for item := range l.queue {
			if err := l.sink.write(item); err != nil {
				l.reportError(fmt.Sprintf("failed to write log entry to database: %v", err))
			}
		}
	}()
}

// Close stops accepting new database log writes and waits for queued writes to finish.
func (l *Logger) Close() {
	l.Mutex.Lock()
	if l.closed {
		l.Mutex.Unlock()
		return
	}
	l.closed = true
	if l.queue != nil {
		close(l.queue)
	}
	l.Mutex.Unlock()
	l.wg.Wait()
}

func (l *Logger) reportError(message string) {
	l.errMu.Lock()
	defer l.errMu.Unlock()
	out := l.errOut
	if out == nil {
		out = os.Stderr
	}
	fmt.Fprintln(out, message)
}

// GetAllDbLogs retrieves all logs from the database.
func GetAllDbLogs(db *mongo.Database) ([]*models.Log, error) {
	// Get all logs from the database, sorted in ascending order of time
	cursor, err := db.Collection("logs").Find(context.Background(), gin.H{}, options.Find().SetSort(gin.H{"time": 1}))
	if err != nil {
		return nil, err
	}

	// Iterate through the cursor and decode each log
	logs := []*models.Log{}
	for cursor.Next(context.Background()) {
		var log models.Log
		err := cursor.Decode(&log)
		if err != nil {
			return nil, err
		}

		logs = append(logs, &log)
	}

	// If no logs, create one
	if len(logs) == 0 {
		_, err = db.Collection("logs").InsertOne(context.Background(), models.NewLog())
		if err != nil {
			return nil, err
		}
	}

	return logs, nil
}

func (s *mongoLogSink) write(item string) error {
	return database.WithTransaction(s.db, func(sc mongo.SessionContext) error {
		// Insert the log into the database
		res := s.db.Collection("logs").FindOneAndUpdate(
			sc,
			gin.H{},
			gin.H{"$push": gin.H{"entries": item}, "$inc": gin.H{"count": 1}},
			options.FindOneAndUpdate().
				SetSort(gin.H{"time": -1}).
				SetReturnDocument(options.After),
		)

		// Check for errors
		if res.Err() != nil {
			return res.Err()
		}

		// Get the log from the result
		var log models.Log
		err := res.Decode(&log)
		if err != nil {
			return err
		}

		// If the log is too long, create a new log in the db
		if log.Count >= DbLogLimit {
			_, err = s.db.Collection("logs").InsertOne(sc, models.NewLog())
			if err != nil {
				return err
			}
		}

		return nil
	})
}

// Logf logs a message to the log file.
// The time is prepended to the message and a newline is appended.
func (l *Logger) memoryLimitValue() int {
	if l.memoryLimit > 0 {
		return l.memoryLimit
	}
	return MemoryLogLimit
}

func (l *Logger) appendMemory(line string) {
	limit := l.memoryLimitValue()
	if len(l.Memory) > limit {
		l.Memory = append([]string(nil), l.Memory[len(l.Memory)-limit:]...)
		l.memoryHead = 0
	}
	if len(l.Memory) < limit {
		l.Memory = append(l.Memory, line)
		return
	}
	if l.memoryHead < 0 || l.memoryHead >= len(l.Memory) {
		l.memoryHead = 0
	}
	l.Memory[l.memoryHead] = line
	l.memoryHead = (l.memoryHead + 1) % len(l.Memory)
}

func (l *Logger) memoryLines() []string {
	limit := l.memoryLimitValue()
	if len(l.Memory) < limit || l.memoryHead == 0 {
		return append([]string(nil), l.Memory...)
	}
	head := l.memoryHead % len(l.Memory)
	lines := make([]string, 0, len(l.Memory))
	lines = append(lines, l.Memory[head:]...)
	lines = append(lines, l.Memory[:head]...)
	return lines
}

func (l *Logger) Logf(t LogType, message string, args ...interface{}) error {
	// Form output string
	userInput := fmt.Sprintf(message, args...)
	output := fmt.Sprintf("[%s] %s | %s", time.Now().Format(time.RFC3339), typeToString(t), userInput)

	l.Mutex.Lock()
	// Write to memory
	l.appendMemory(output)

	// Queue the database write without waiting for the database.
	dropped := false
	if l.sink != nil && l.queue != nil && !l.closed {
		select {
		case l.queue <- output:
		default:
			dropped = true
		}
	}
	l.Mutex.Unlock()

	if dropped {
		l.reportError("log queue is full; dropping database log entry: " + output)
	}

	return nil
}

// SystemLogf logs a message with the System LogType.
func (l *Logger) SystemLogf(message string, args ...interface{}) error {
	return l.Logf(System, message, args...)
}

// JudgeLogf logs a message with the Judge LogType.
// This will include a judge and project (if defined) in the log message.
func (l *Logger) JudgeLogf(judge *models.Judge, message string, args ...interface{}) error {
	if judge == nil {
		return l.Logf(Judge, message, args...)
	}

	judgeDisplay := fmt.Sprintf("Judge %s (%s) | ", judge.Name, judge.Id.Hex())
	judgeArgs := append([]interface{}{judgeDisplay}, args...)
	return l.Logf(Judge, "%s"+message, judgeArgs...)
}

// AdminLogf logs a message with the Admin LogType.
func (l *Logger) AdminLogf(message string, args ...interface{}) error {
	return l.Logf(Admin, message, args...)
}

// typeToString converts a LogType to a string.
func typeToString(t LogType) string {
	switch t {
	case System:
		return "SYSTEM"
	case Admin:
		return "ADMIN "
	case Judge:
		return "JUDGE "
	default:
		return "UNDEF "
	}
}

// Get returns the log file contents as a string.
func (l *Logger) Get() string {
	page, _ := l.GetPage(0, -1)
	return page
}

// GetPage returns a newline-joined page of log entries starting at offset,
// together with the total number of entries currently retained in memory.
// A non-positive limit returns all entries from offset onward.
func (l *Logger) GetPage(offset, limit int) (string, int) {
	l.Mutex.Lock()
	defer l.Mutex.Unlock()

	entries := l.memoryLines()
	total := len(entries)
	if offset < 0 {
		offset = 0
	}
	if offset > total {
		offset = total
	}
	end := total
	if limit > 0 && limit < end-offset {
		end = offset + limit
	}
	return strings.Join(entries[offset:end], "\n"), total
}
