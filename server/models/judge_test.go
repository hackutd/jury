package models

import "testing"

// TestRandCodeFormat verifies judge codes keep the 8 digit numeric shape that
// the login page and emails expect.
func TestRandCodeFormat(t *testing.T) {
	code, err := RandCode()
	if err != nil {
		t.Fatalf("RandCode returned an error: %s", err)
	}

	if len(code) != 8 {
		t.Fatalf("RandCode should return 8 digits, got %q", code)
	}
	for _, c := range code {
		if c < '0' || c > '9' {
			t.Fatalf("RandCode should return digits only, got %q", code)
		}
	}
	if code[0] == '0' {
		t.Fatalf("RandCode should not return a leading zero, got %q", code)
	}
}
