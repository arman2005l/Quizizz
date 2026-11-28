package service

import (
	"strings"
	"unicode/utf8"
)

const MaxQuestions = 100

type QuizInput struct {
	Title            string `json:"title"`
	EntryWindowSec   int32  `json:"entry_window_sec"`
	DurationSec      int32  `json:"duration_sec"`
	ShuffleQuestions bool   `json:"shuffle_questions"`
	ShuffleChoices   bool   `json:"shuffle_choices"`
	AllowBack        bool   `json:"allow_back"`
	RequireStudentID bool   `json:"require_student_id"`
}

func DefaultQuiz() QuizInput {
	return QuizInput{EntryWindowSec: 900, DurationSec: 300, AllowBack: true}
}

func (quiz *QuizInput) Validate() bool {
	quiz.Title = strings.TrimSpace(quiz.Title)
	return validText(quiz.Title, 160) && validTimer(quiz.EntryWindowSec) && validTimer(quiz.DurationSec)
}

func validTimer(seconds int32) bool { return seconds >= 1 && seconds <= 14400 }

type QuestionInput struct {
	Kind         string   `json:"kind"`
	Prompt       string   `json:"prompt"`
	Options      []string `json:"options"`
	CorrectIndex *int     `json:"correct_index"`
	Points       int32    `json:"points"`
}

func (question *QuestionInput) Validate() bool {
	question.Prompt = strings.TrimSpace(question.Prompt)
	if !validText(question.Prompt, 2000) || question.Points < 0 || question.Points > 100 ||
		len(question.Options) < 2 || len(question.Options) > 6 || question.CorrectIndex == nil ||
		*question.CorrectIndex < 0 || *question.CorrectIndex >= len(question.Options) {
		return false
	}
	switch question.Kind {
	case "true_false":
		return len(question.Options) == 2 && question.Options[0] == "true" && question.Options[1] == "false"
	case "single_choice":
		for index, option := range question.Options {
			question.Options[index] = strings.TrimSpace(option)
			if !validText(question.Options[index], 400) {
				return false
			}
		}
		return true
	default:
		return false
	}
}

func validText(value string, limit int) bool {
	return value != "" && !strings.ContainsRune(value, 0) && utf8.RuneCountInString(value) <= limit
}
