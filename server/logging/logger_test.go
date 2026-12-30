package logging

import (
	"testing"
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
