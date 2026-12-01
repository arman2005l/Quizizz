package service

import (
	"sort"
	"time"
)

type ClassAttempt struct {
	ID                      int64
	Name, StudentID, Status string
	Score, MaxScore         int64
	CorrectQuestions        map[int64]bool
}

type ClassExam struct {
	ID, QuizID int64
	QuizTitle  string
	Date       time.Time
	Attempts   []ClassAttempt
	Questions  []AnalyticsQuestion
}

type ClassExamSummary struct {
	ExamID         int64     `json:"exam_id"`
	QuizID         int64     `json:"quiz_id"`
	QuizTitle      string    `json:"quiz_title"`
	Date           time.Time `json:"date"`
	Participants   int       `json:"participants"`
	AveragePercent float64   `json:"average_percent"`
	MedianPercent  float64   `json:"median_percent"`
}

type ClassStudent struct {
	Name           string            `json:"name"`
	StudentID      string            `json:"student_id"`
	MatchBasis     string            `json:"match_basis"`
	ExamsTaken     int               `json:"exams_taken"`
	ExamsMissed    int               `json:"exams_missed"`
	AveragePercent float64           `json:"average_percent"`
	BestPercent    float64           `json:"best_percent"`
	LatestPercent  float64           `json:"latest_percent"`
	History        map[int64]float64 `json:"history"`
}

type ClassQuestionDifficulty struct {
	QuestionID     int64   `json:"question_id"`
	QuizID         int64   `json:"quiz_id"`
	QuizTitle      string  `json:"quiz_title"`
	Text           string  `json:"text"`
	Attempts       int     `json:"attempts"`
	CorrectPercent float64 `json:"correct_percent"`
}

type ClassAnalytics struct {
	Exams                []ClassExamSummary        `json:"exams"`
	Students             []ClassStudent            `json:"students"`
	Questions            []ClassQuestionDifficulty `json:"questions"`
	ExamsHeld            int                       `json:"exams_held"`
	AverageParticipation float64                   `json:"average_participation"`
	OverallAverage       float64                   `json:"overall_average"`
}

func CalculateClassAnalytics(exams []ClassExam) ClassAnalytics {
	result := ClassAnalytics{Exams: []ClassExamSummary{}, Students: []ClassStudent{}, Questions: []ClassQuestionDifficulty{}, ExamsHeld: len(exams)}
	ordered := append([]ClassExam(nil), exams...)
	sort.Slice(ordered, func(i, j int) bool {
		if ordered[i].Date.Equal(ordered[j].Date) {
			return ordered[i].ID < ordered[j].ID
		}
		return ordered[i].Date.Before(ordered[j].Date)
	})
	type studentAccumulator struct {
		student ClassStudent
		sum     float64
	}
	type questionAccumulator struct {
		question ClassQuestionDifficulty
		correct  int
	}
	students := map[string]*studentAccumulator{}
	questions := map[int64]*questionAccumulator{}
	var overallSum float64
	var total int
	for _, exam := range ordered {
		summary := ClassExamSummary{ExamID: exam.ID, QuizID: exam.QuizID, QuizTitle: exam.QuizTitle, Date: exam.Date}
		var percentages []float64
		perExam := map[string]ClassAttempt{}
		for _, question := range exam.Questions {
			if questions[question.ID] == nil {
				questions[question.ID] = &questionAccumulator{question: ClassQuestionDifficulty{QuestionID: question.ID, QuizID: exam.QuizID, QuizTitle: exam.QuizTitle, Text: question.Text}}
			}
		}
		for _, attempt := range exam.Attempts {
			if attempt.Status != "submitted" && attempt.Status != "did_not_start" {
				continue
			}
			percent := Percent(attempt.Score, attempt.MaxScore)
			percentages = append(percentages, percent)
			overallSum += percent
			total++
			key := classStudentKey(attempt)
			if previous, ok := perExam[key]; !ok || attempt.ID > previous.ID {
				perExam[key] = attempt
			}
			for _, question := range exam.Questions {
				acc := questions[question.ID]
				acc.question.Attempts++
				if attempt.CorrectQuestions[question.ID] {
					acc.correct++
				}
			}
		}
		summary.Participants = len(percentages)
		stats := summarize(percentages)
		summary.AveragePercent, summary.MedianPercent = stats.Average, stats.Median
		result.Exams = append(result.Exams, summary)
		for key, attempt := range perExam {
			acc := students[key]
			if acc == nil {
				basis := "name_approx"
				if NormalizeStudent(attempt.StudentID) != "" {
					basis = "student_id"
				}
				acc = &studentAccumulator{student: ClassStudent{MatchBasis: basis, History: map[int64]float64{}}}
				students[key] = acc
			}
			percent := Percent(attempt.Score, attempt.MaxScore)
			acc.student.History[exam.ID] = percent
			acc.student.Name, acc.student.StudentID = attempt.Name, attempt.StudentID
			acc.student.ExamsTaken++
			acc.student.LatestPercent = percent
			acc.student.BestPercent = max(acc.student.BestPercent, percent)
			acc.sum += percent
		}
	}
	for _, acc := range students {
		acc.student.ExamsMissed = len(ordered) - acc.student.ExamsTaken
		acc.student.AveragePercent = acc.sum / float64(acc.student.ExamsTaken)
		result.Students = append(result.Students, acc.student)
	}
	sort.Slice(result.Students, func(i, j int) bool {
		left, right := result.Students[i], result.Students[j]
		if NormalizeStudent(left.Name) != NormalizeStudent(right.Name) {
			return NormalizeStudent(left.Name) < NormalizeStudent(right.Name)
		}
		if left.MatchBasis != right.MatchBasis {
			return left.MatchBasis < right.MatchBasis
		}
		return NormalizeStudent(left.StudentID) < NormalizeStudent(right.StudentID)
	})
	for _, acc := range questions {
		if acc.question.Attempts == 0 {
			continue
		}
		acc.question.CorrectPercent = Percent(int64(acc.correct), int64(acc.question.Attempts))
		result.Questions = append(result.Questions, acc.question)
	}
	sort.Slice(result.Questions, func(i, j int) bool {
		left, right := result.Questions[i], result.Questions[j]
		if left.CorrectPercent != right.CorrectPercent {
			return left.CorrectPercent < right.CorrectPercent
		}
		return left.QuestionID < right.QuestionID
	})
	if len(exams) > 0 {
		result.AverageParticipation = float64(total) / float64(len(exams))
	}
	if total > 0 {
		result.OverallAverage = overallSum / float64(total)
	}
	return result
}

func classStudentKey(attempt ClassAttempt) string {
	if id := NormalizeStudent(attempt.StudentID); id != "" {
		return "id:" + id
	}
	return "name:" + NormalizeStudent(attempt.Name)
}
