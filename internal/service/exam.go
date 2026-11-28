package service

import (
	"crypto/rand"
	"strings"
	"time"
)

const JoinAlphabet = "23456789ABCDEFGHJKLMNPQRSTUVWXYZ"

func NewJoinCode() (string, error) {
	var bytes [6]byte
	if _, err := rand.Read(bytes[:]); err != nil {
		return "", err
	}
	for index, value := range bytes {
		bytes[index] = JoinAlphabet[int(value)%len(JoinAlphabet)]
	}
	return string(bytes[:]), nil
}

func ValidJoinCode(code string) bool {
	return len(code) == 6 && strings.Trim(code, JoinAlphabet) == ""
}

type Phase string

const (
	Open            Phase = "open"
	InProgress      Phase = "in_progress"
	AwaitingResults Phase = "awaiting_results"
	ResultsReleased Phase = "results_released"
)

type ExamTimes struct {
	StartsAt, EntryEndsAt, ResultsReleasedAt time.Time
	Duration                                 time.Duration
}

func (times ExamTimes) Joinable(now time.Time) bool {
	return !now.Before(times.StartsAt) && now.Before(times.EntryEndsAt)
}

func (times ExamTimes) PhaseAt(now time.Time) Phase {
	switch {
	case times.Joinable(now):
		return Open
	case now.Before(times.EntryEndsAt.Add(times.Duration)):
		return InProgress
	case times.ResultsReleasedAt.IsZero() || now.Before(times.ResultsReleasedAt):
		return AwaitingResults
	default:
		return ResultsReleased
	}
}
