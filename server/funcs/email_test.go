package funcs

import (
	"testing"
)

func TestCheckEmail(t *testing.T) {
	tests := []struct {
		email string
		want  bool
	}{
		{email: "alice@example.com", want: true},
		{email: "alice.bob+tag@sub.example.com", want: true},
		{email: "Name <a@b.com>", want: true},
		{email: "not-an-email", want: false},
		{email: "a.b.com", want: false},
		{email: "", want: false},
	}
	for _, tt := range tests {
		if got := CheckEmail(tt.email); got != tt.want {
			t.Errorf("CheckEmail(%q) = %v, want %v", tt.email, got, tt.want)
		}
	}
}
