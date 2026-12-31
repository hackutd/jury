package logging

import (
	"strings"
	"testing"

	"server/models"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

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
