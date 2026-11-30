package service

import "testing"

func TestCalculateAnalytics(t *testing.T) {
	questions := []AnalyticsQuestion{{ID: 8, Text: "First", Options: []string{"A", "B"}, Correct: 1}, {ID: 3, Text: "Second", Options: []string{"Yes", "No"}, Correct: 0}}
	empty := CalculateAnalytics(nil, questions)
	if empty.Score != (Statistics{}) || empty.Percent != (Statistics{}) || empty.Distribution != ([10]int{}) || empty.Questions[0].UnansweredPercent != 0 {
		t.Fatalf("empty: %+v", empty)
	}
	single := AttemptStat{Status: "submitted", Score: 10, MaxScore: 10, Answers: map[int64]int{8: 1}}
	result := CalculateAnalytics([]AttemptStat{single}, questions)
	if result.Score != (Statistics{10, 10, 10, 10}) || result.Percent != (Statistics{100, 100, 100, 100}) || result.Distribution[9] != 1 || result.Questions[0].CorrectPercent != 100 || result.Questions[1].UnansweredPercent != 100 {
		t.Fatalf("single: %+v", result)
	}
	attempts := []AttemptStat{single, {Status: "submitted", Score: 5, MaxScore: 10, Answers: map[int64]int{8: 0}}, {Status: "submitted", Score: 5, MaxScore: 10, Answers: map[int64]int{8: 1}}, {Status: "did_not_start"}, {Status: "in_progress", Score: 99, MaxScore: 100}}
	result = CalculateAnalytics(attempts, questions)
	if result.Score != (Statistics{5, 5, 0, 10}) || result.Percent != (Statistics{50, 50, 0, 100}) || result.Distribution[0] != 1 || result.Distribution[5] != 2 || result.Distribution[9] != 1 || result.Counts["submitted"] != 3 || result.Counts["did_not_start"] != 1 {
		t.Fatalf("ties: %+v", result)
	}
	if result.Questions[0].ID != 8 || result.Questions[0].CorrectPercent != 50 || result.Questions[0].UnansweredPercent != 25 || result.Questions[0].Options[0].Count != 1 || result.Questions[0].Options[1].Count != 2 || result.Questions[1].UnansweredPercent != 100 {
		t.Fatalf("questions: %+v", result.Questions)
	}
	unanswered := CalculateAnalytics([]AttemptStat{{Status: "submitted", MaxScore: 10}}, questions)
	for _, question := range unanswered.Questions {
		if question.UnansweredPercent != 100 || question.CorrectPercent != 0 {
			t.Fatalf("unanswered: %+v", question)
		}
	}
}
