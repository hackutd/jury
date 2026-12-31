package logging

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"server/models"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

type recordingSink struct {
	mu      sync.Mutex
	entries []string
	err     error
}

func (s *recordingSink) write(item string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.entries = append(s.entries, item)
	return s.err
}

func (s *recordingSink) snapshot() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.entries...)
}

type blockingSink struct {
	started chan struct{}
	release chan struct{}
	once    sync.Once
}

func (s *blockingSink) write(string) error {
	s.once.Do(func() { close(s.started) })
	<-s.release
	return nil
}

func TestTypeToString(t *testing.T) {
	tests := []struct {
		input LogType
		want  string
	}{
		{input: System, want: "SYSTEM"},
		{input: Admin, want: "ADMIN "},
		{input: Judge, want: "JUDGE "},
		{input: LogType(99), want: "UNDEF "},
	}
	for _, tt := range tests {
		got := typeToString(tt.input)
		if got != tt.want {
			t.Errorf("typeToString(%d) = %q, want %q", tt.input, got, tt.want)
		}
		if len(got) != 6 {
			t.Errorf("typeToString(%d) = %q has length %d, want 6", tt.input, got, len(got))
		}
	}
}

func TestGetJoinedMemory(t *testing.T) {
	logger := &Logger{Memory: []string{"one", "two", "three"}}
	if got, want := logger.Get(), "one\ntwo\nthree"; got != want {
		t.Fatalf("Get() = %q, want %q", got, want)
	}

	empty := &Logger{Memory: []string{}}
	if got := empty.Get(); got != "" {
		t.Fatalf("Get() on empty = %q, want empty string", got)
	}
}

func TestJudgeLogfDoesNotInterpretJudgeNameAsFormat(t *testing.T) {
	tests := []struct {
		name      string
		judgeName string
	}{
		{name: "percent", judgeName: "100% Cotton"},
		{name: "format verb", judgeName: "50%d"},
		{name: "format verb with arg", judgeName: "judge %s"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			logger := &Logger{}
			judge := &models.Judge{
				Id:   primitive.NewObjectID(),
				Name: tt.judgeName,
			}

			if err := logger.JudgeLogf(judge, "Finished project %s", "project-id"); err != nil {
				t.Fatalf("JudgeLogf() returned error: %v", err)
			}

			line := logger.Get()
			if !strings.Contains(line, "Judge "+tt.judgeName+" ("+judge.Id.Hex()+")") {
				t.Fatalf("log line should contain literal judge name, got %q", line)
			}
			if !strings.Contains(line, "Finished project project-id") {
				t.Fatalf("log arguments should be applied to the message, got %q", line)
			}
			if strings.Contains(line, "%!") {
				t.Fatalf("log line contains a formatting error: %q", line)
			}
		})
	}
}

func TestJudgeLogfNilJudge(t *testing.T) {
	logger := &Logger{}
	if err := logger.JudgeLogf(nil, "Invalid judge log in attempt"); err != nil {
		t.Fatalf("JudgeLogf(nil) returned error: %v", err)
	}
	if got := logger.Get(); !strings.Contains(got, "| Invalid judge log in attempt") {
		t.Fatalf("unexpected log line for nil judge: %q", got)
	}
}

func TestLoggerMemoryRingBufferEvictsOldest(t *testing.T) {
	logger := &Logger{memoryLimit: 3}
	for i := 1; i <= 5; i++ {
		if err := logger.SystemLogf("entry %d", i); err != nil {
			t.Fatalf("SystemLogf() returned error: %v", err)
		}
	}

	if len(logger.Memory) != 3 {
		t.Fatalf("memory holds %d entries, want capacity 3", len(logger.Memory))
	}
	lines := strings.Split(logger.Get(), "\n")
	if len(lines) != 3 {
		t.Fatalf("Get() returned %d lines, want 3: %q", len(lines), lines)
	}
	for i, want := range []string{"entry 3", "entry 4", "entry 5"} {
		if !strings.Contains(lines[i], want) {
			t.Fatalf("line %d = %q, want it to contain %q", i, lines[i], want)
		}
	}
}

func TestLoggerGetPage(t *testing.T) {
	logger := &Logger{}
	for i := 1; i <= 5; i++ {
		if err := logger.SystemLogf("entry %d", i); err != nil {
			t.Fatalf("SystemLogf() returned error: %v", err)
		}
	}

	tests := []struct {
		name      string
		offset    int
		limit     int
		wantCount int
		wantFirst string
		wantLast  string
		wantTotal int
	}{
		{name: "first page", offset: 0, limit: 2, wantCount: 2, wantFirst: "entry 1", wantLast: "entry 2", wantTotal: 5},
		{name: "middle page", offset: 2, limit: 2, wantCount: 2, wantFirst: "entry 3", wantLast: "entry 4", wantTotal: 5},
		{name: "partial final page", offset: 4, limit: 2, wantCount: 1, wantFirst: "entry 5", wantLast: "entry 5", wantTotal: 5},
		{name: "offset past end", offset: 10, limit: 2, wantCount: 0, wantTotal: 5},
		{name: "negative offset clamps to start", offset: -5, limit: 2, wantCount: 2, wantFirst: "entry 1", wantLast: "entry 2", wantTotal: 5},
		{name: "non-positive limit returns all", offset: 0, limit: 0, wantCount: 5, wantFirst: "entry 1", wantLast: "entry 5", wantTotal: 5},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			page, total := logger.GetPage(tt.offset, tt.limit)
			if total != tt.wantTotal {
				t.Fatalf("total = %d, want %d", total, tt.wantTotal)
			}
			lines := []string{}
			if page != "" {
				lines = strings.Split(page, "\n")
			}
			if len(lines) != tt.wantCount {
				t.Fatalf("page has %d lines, want %d: %q", len(lines), tt.wantCount, page)
			}
			if tt.wantCount > 0 {
				if !strings.Contains(lines[0], tt.wantFirst) {
					t.Fatalf("first line = %q, want it to contain %q", lines[0], tt.wantFirst)
				}
				if !strings.Contains(lines[len(lines)-1], tt.wantLast) {
					t.Fatalf("last line = %q, want it to contain %q", lines[len(lines)-1], tt.wantLast)
				}
			}
		})
	}
}

func TestLoggerWritesAsynchronouslyInOrder(t *testing.T) {
	sink := &recordingSink{}
	var errOut bytes.Buffer
	logger := newLoggerWithSink(sink, &errOut)

	for i := range 5 {
		if err := logger.SystemLogf("message %d", i); err != nil {
			t.Fatalf("SystemLogf() returned error: %v", err)
		}
	}
	logger.Close()

	entries := sink.snapshot()
	if len(entries) != 5 {
		t.Fatalf("sink received %d entries, want 5", len(entries))
	}
	for i, entry := range entries {
		want := "message " + string(rune('0'+i))
		if !strings.Contains(entry, want) {
			t.Fatalf("entry %d = %q, want it to contain %q", i, entry, want)
		}
	}
	if errOut.Len() != 0 {
		t.Fatalf("unexpected error output: %q", errOut.String())
	}
}

func TestLoggerReportsSinkErrors(t *testing.T) {
	sink := &recordingSink{err: errors.New("mongo unavailable")}
	var errOut bytes.Buffer
	logger := newLoggerWithSink(sink, &errOut)

	logger.SystemLogf("entry that fails to persist")
	logger.Close()

	output := errOut.String()
	if !strings.Contains(output, "failed to write log entry") {
		t.Fatalf("error output should report a failed log write, got %q", output)
	}
	if !strings.Contains(output, "mongo unavailable") {
		t.Fatalf("error output should include the sink error, got %q", output)
	}
	if got := logger.Get(); !strings.Contains(got, "entry that fails to persist") {
		t.Fatalf("entry should still be retained in memory, got %q", got)
	}
}

func TestLoggerDoesNotBlockWhileSinkIsSlow(t *testing.T) {
	sink := &blockingSink{
		started: make(chan struct{}),
		release: make(chan struct{}),
	}
	logger := newLoggerWithSink(sink, io.Discard)

	logger.SystemLogf("first")
	select {
	case <-sink.started:
	case <-time.After(time.Second):
		close(sink.release)
		logger.Close()
		t.Fatal("timed out waiting for the writer to start")
	}

	done := make(chan struct{})
	go func() {
		logger.SystemLogf("second")
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		close(sink.release)
		logger.Close()
		t.Fatal("Logf blocked while a database write was in progress")
	}

	close(sink.release)
	logger.Close()
}
