package models

import "testing"

func TestNewLog(t *testing.T) {
	before := GetCurrTime()
	log := NewLog()
	after := GetCurrTime()

	if log.Count != 0 {
		t.Fatalf("Count = %d, want 0", log.Count)
	}
	if log.Entries == nil || len(log.Entries) != 0 {
		t.Fatalf("Entries should be non-nil empty slice, got %#v", log.Entries)
	}
	if log.Time < before || log.Time > after {
		t.Fatalf("Time = %d, want within [%d, %d]", log.Time, before, after)
	}
}
