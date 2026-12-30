package models

import (
	"testing"
	"time"
)

func TestClockStatePauseWhenNotRunningIsNoop(t *testing.T) {
	c := &ClockState{StartTime: 10, PauseTime: 20, Running: false}
	before := *c
	c.Pause()
	if *c != before {
		t.Fatalf("Pause changed stopped clock: got %+v, want %+v", *c, before)
	}
}

func TestClockStateResumeWhenRunningIsNoop(t *testing.T) {
	c := &ClockState{StartTime: 10, PauseTime: 20, Running: true}
	before := *c
	c.Resume()
	if *c != before {
		t.Fatalf("Resume changed running clock: got %+v, want %+v", *c, before)
	}
}

func TestClockStateResumePauseAndDuration(t *testing.T) {
	c := NewClockState()

	resumeBefore := GetCurrTime()
	c.Resume()
	resumeAfter := GetCurrTime()
	if !c.Running {
		t.Fatal("expected clock to be running after Resume")
	}
	if c.StartTime < resumeBefore || c.StartTime > resumeAfter {
		t.Fatalf("StartTime = %d, want within [%d, %d]", c.StartTime, resumeBefore, resumeAfter)
	}

	time.Sleep(30 * time.Millisecond)
	pauseBefore := GetCurrTime()
	c.Pause()
	pauseAfter := GetCurrTime()
	if c.Running {
		t.Fatal("expected clock to be paused after Pause")
	}
	minPause := pauseBefore - resumeAfter
	maxPause := pauseAfter - resumeBefore
	if c.PauseTime < minPause || c.PauseTime > maxPause {
		t.Fatalf("PauseTime = %d, want within [%d, %d]", c.PauseTime, minPause, maxPause)
	}
	if c.PauseTime < 20 {
		t.Fatalf("PauseTime = %d after 30ms sleep, want at least 20", c.PauseTime)
	}
	firstPause := c.PauseTime
	if got := c.GetDuration(); got != firstPause {
		t.Fatalf("GetDuration paused = %d, want exactly PauseTime %d", got, firstPause)
	}

	resumeBefore = GetCurrTime()
	c.Resume()
	resumeAfter = GetCurrTime()
	time.Sleep(30 * time.Millisecond)
	pauseBefore = GetCurrTime()
	c.Pause()
	pauseAfter = GetCurrTime()
	delta := c.PauseTime - firstPause
	minDelta := pauseBefore - resumeAfter
	maxDelta := pauseAfter - resumeBefore
	if delta < minDelta || delta > maxDelta {
		t.Fatalf("PauseTime grew by %d, want within [%d, %d]", delta, minDelta, maxDelta)
	}
	if delta < 20 {
		t.Fatalf("PauseTime grew by %d after 30ms sleep, want at least 20", delta)
	}
}

func TestClockStateReset(t *testing.T) {
	c := &ClockState{StartTime: 123, PauseTime: 456, Running: true}
	c.Reset()
	if *c != (ClockState{}) {
		t.Fatalf("Reset left %+v, want zero state", *c)
	}
}

func TestClockStateGetDurationRunning(t *testing.T) {
	before := GetCurrTime()
	c := &ClockState{StartTime: before - 50, PauseTime: 100, Running: true}
	got := c.GetDuration()
	after := GetCurrTime()

	minWant := c.PauseTime + 50
	maxWant := c.PauseTime + 50 + (after - before)
	if got < minWant || got > maxWant {
		t.Fatalf("GetDuration running = %d, want within [%d, %d]", got, minWant, maxWant)
	}
}
