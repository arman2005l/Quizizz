package service

import (
	"testing"
	"time"
)

func TestExamPhase(t *testing.T) {
	start := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	entryEnd := start.Add(15 * time.Minute)
	duration := 5 * time.Minute
	release := entryEnd.Add(duration + time.Second)
	for _, test := range []struct {
		name                   string
		now, entryEnd, release time.Time
		phase                  Phase
	}{
		{"before start", start.Add(-time.Nanosecond), entryEnd, release, InProgress},
		{"at start", start, entryEnd, release, Open},
		{"last second of entry", entryEnd.Add(-time.Second), entryEnd, release, Open},
		{"last instant of entry", entryEnd.Add(-time.Nanosecond), entryEnd, release, Open},
		{"entry deadline", entryEnd, entryEnd, release, InProgress},
		{"last possible attempt still running", entryEnd.Add(duration - time.Nanosecond), entryEnd, release, InProgress},
		{"attempt deadline", entryEnd.Add(duration), entryEnd, release, AwaitingResults},
		{"at release", release, entryEnd, release, ResultsReleased},
		{"release cannot bypass duration", entryEnd, entryEnd, entryEnd, InProgress},
		{"no release recorded", release.Add(time.Hour), entryEnd, time.Time{}, AwaitingResults},
		{"early close", start.Add(time.Minute), start.Add(time.Minute), time.Time{}, InProgress},
		{"early close ends outstanding time sooner", start.Add(time.Minute + duration), start.Add(time.Minute), time.Time{}, AwaitingResults},
	} {
		t.Run(test.name, func(t *testing.T) {
			times := ExamTimes{StartsAt: start, EntryEndsAt: test.entryEnd, Duration: duration, ResultsReleasedAt: test.release}
			if got := times.PhaseAt(test.now); got != test.phase {
				t.Fatalf("phase = %s, want %s", got, test.phase)
			}
			if got := times.Joinable(test.now); got != (test.phase == Open) {
				t.Fatalf("joinable = %t, phase = %s", got, test.phase)
			}
		})
	}
}

func TestJoinCodeFormat(t *testing.T) {
	for range 128 {
		code, err := NewJoinCode()
		if err != nil || !ValidJoinCode(code) {
			t.Fatalf("code = %q, error = %v", code, err)
		}
	}
	for _, code := range []string{"2345O9", "2345I9", "234509", "234519", "2345", "2345678"} {
		if ValidJoinCode(code) {
			t.Errorf("accepted %q", code)
		}
	}
}
