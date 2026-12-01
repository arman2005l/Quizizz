package service

import (
	"bytes"
	"encoding/csv"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestCalculateClassAnalytics(t *testing.T) {
	date := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	attempt := func(id int64, name, studentID string, score int64) ClassAttempt {
		return ClassAttempt{ID: id, Name: name, StudentID: studentID, Status: "submitted", Score: score, MaxScore: 100, CorrectQuestions: map[int64]bool{1: score == 100}}
	}
	exam := func(id int64, attempts ...ClassAttempt) ClassExam {
		return ClassExam{ID: id, QuizID: 1, QuizTitle: "Quiz", Date: date, Attempts: attempts, Questions: []AnalyticsQuestion{{ID: 1, Text: "First"}, {ID: 2, Text: "Second"}}}
	}
	tests := []struct {
		name                   string
		exams                  []ClassExam
		participants           []int
		averages               []float64
		medians                []float64
		students               []ClassStudent
		overall, participation float64
	}{
		{name: "empty", participants: []int{}, averages: []float64{}, medians: []float64{}, students: []ClassStudent{}},
		{name: "one exam", exams: []ClassExam{exam(1, attempt(1, "A", "1", 100), attempt(2, "B", "", 50), ClassAttempt{ID: 3, Status: "in_progress", Score: 100, MaxScore: 100})}, participants: []int{2}, averages: []float64{75}, medians: []float64{75}, students: []ClassStudent{
			{Name: "A", StudentID: "1", MatchBasis: "student_id", ExamsTaken: 1, AveragePercent: 100, BestPercent: 100, LatestPercent: 100},
			{Name: "B", MatchBasis: "name_approx", ExamsTaken: 1, AveragePercent: 50, BestPercent: 50, LatestPercent: 50},
		}, overall: 75, participation: 2},
		{name: "same name with and without id; missed exams and tied dates", exams: []ClassExam{exam(2, attempt(3, "Ali", "1", 40)), exam(1, attempt(1, "Ali", "1", 100), attempt(2, "Ali", "", 80))}, participants: []int{2, 1}, averages: []float64{90, 40}, medians: []float64{90, 40}, students: []ClassStudent{
			{Name: "Ali", MatchBasis: "name_approx", ExamsTaken: 1, ExamsMissed: 1, AveragePercent: 80, BestPercent: 80, LatestPercent: 80},
			{Name: "Ali", StudentID: "1", MatchBasis: "student_id", ExamsTaken: 2, AveragePercent: 70, BestPercent: 100, LatestPercent: 40},
		}, overall: 220.0 / 3, participation: 1.5},
		{name: "Persian Arabic variants", exams: []ClassExam{exam(1, attempt(1, "علي كاظم", "", 60), attempt(2, "First", "ك۱", 100)), exam(2, attempt(3, "علی کاظم", "", 80), attempt(4, "Renamed", "ک۱", 0))}, participants: []int{2, 2}, averages: []float64{80, 40}, medians: []float64{80, 40}, students: []ClassStudent{
			{Name: "Renamed", StudentID: "ک۱", MatchBasis: "student_id", ExamsTaken: 2, AveragePercent: 50, BestPercent: 100, LatestPercent: 0},
			{Name: "علی کاظم", MatchBasis: "name_approx", ExamsTaken: 2, AveragePercent: 70, BestPercent: 80, LatestPercent: 80},
		}, overall: 60, participation: 2},
		{name: "no finalized attempts", exams: []ClassExam{exam(1, ClassAttempt{Status: "not_started"})}, participants: []int{0}, averages: []float64{0}, medians: []float64{0}, students: []ClassStudent{}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := CalculateClassAnalytics(tc.exams)
			participants := []int{}
			averages := []float64{}
			medians := []float64{}
			for _, summary := range got.Exams {
				participants = append(participants, summary.Participants)
				averages = append(averages, summary.AveragePercent)
				medians = append(medians, summary.MedianPercent)
			}
			for index := range got.Students {
				history := got.Students[index].History
				if len(history) != got.Students[index].ExamsTaken {
					t.Fatalf("history: %v", history)
				}
				got.Students[index].History = nil
			}
			if !reflect.DeepEqual(participants, tc.participants) || !reflect.DeepEqual(averages, tc.averages) || !reflect.DeepEqual(medians, tc.medians) || !reflect.DeepEqual(got.Students, tc.students) || got.OverallAverage != tc.overall || got.AverageParticipation != tc.participation || got.ExamsHeld != len(tc.exams) {
				t.Fatalf("analytics: %+v", got)
			}
		})
	}
}

func TestClassDifficultyAndTies(t *testing.T) {
	attempt := ClassAttempt{ID: 1, Status: "submitted", Score: 1, MaxScore: 2, Name: "A", CorrectQuestions: map[int64]bool{1: true}}
	exams := []ClassExam{{ID: 1, QuizID: 1, Questions: []AnalyticsQuestion{{ID: 1, Text: "A"}, {ID: 2, Text: "B"}}, Attempts: []ClassAttempt{attempt}}, {ID: 2, QuizID: 1, Questions: []AnalyticsQuestion{{ID: 1, Text: "A"}, {ID: 2, Text: "B"}}, Attempts: []ClassAttempt{{ID: 2, Status: "did_not_start", Name: "B"}}}, {ID: 3, QuizID: 2, Questions: []AnalyticsQuestion{{ID: 3, Text: "A"}}, Attempts: []ClassAttempt{{ID: 3, Status: "submitted", Name: "C"}}}}
	got := CalculateClassAnalytics(exams)
	if len(got.Questions) != 3 || got.Questions[0].QuestionID != 2 || got.Questions[1].QuestionID != 3 || got.Questions[2].QuestionID != 1 || got.Questions[2].CorrectPercent != 50 || got.Questions[2].Attempts != 2 {
		t.Fatal(got.Questions)
	}
}

func TestClassRosterCSV(t *testing.T) {
	var buffer bytes.Buffer
	if err := WriteClassRosterCSV(&buffer, []ClassStudent{{Name: "=نام", StudentID: "+123", MatchBasis: "student_id", ExamsTaken: 2, ExamsMissed: 1, AveragePercent: 75.5, BestPercent: 100, LatestPercent: 51}}); err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(buffer.Bytes(), []byte{0xef, 0xbb, 0xbf}) {
		t.Fatal("missing BOM")
	}
	rows, err := csv.NewReader(strings.NewReader(buffer.String()[3:])).ReadAll()
	if err != nil || len(rows) != 2 || !reflect.DeepEqual(rows[1], []string{"'=نام", "'+123", "student_id", "2", "1", "75.50", "100.00", "51.00"}) {
		t.Fatalf("%v %v", rows, err)
	}
}
