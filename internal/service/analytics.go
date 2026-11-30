package service

import "sort"

type AttemptStat struct {
	Status          string
	Score, MaxScore int64
	Answers         map[int64]int
}

type AnalyticsQuestion struct {
	ID      int64
	Text    string
	Options []string
	Correct int
}

type Statistics struct {
	Average float64 `json:"average"`
	Median  float64 `json:"median"`
	Min     float64 `json:"min"`
	Max     float64 `json:"max"`
}

type OptionStat struct {
	Index int    `json:"index"`
	Text  string `json:"text"`
	Count int    `json:"count"`
}

type QuestionStat struct {
	ID                int64        `json:"question_id"`
	Text              string       `json:"text"`
	CorrectPercent    float64      `json:"correct_percent"`
	UnansweredPercent float64      `json:"unanswered_percent"`
	Options           []OptionStat `json:"options"`
}

type Analytics struct {
	Counts       map[string]int `json:"counts"`
	Score        Statistics     `json:"score"`
	Percent      Statistics     `json:"percent"`
	Distribution [10]int        `json:"distribution"`
	Questions    []QuestionStat `json:"questions"`
}

func Percent(score, maximum int64) float64 {
	if maximum <= 0 {
		return 0
	}
	return float64(score) * 100 / float64(maximum)
}

func summarize(values []float64) Statistics {
	if len(values) == 0 {
		return Statistics{}
	}
	sort.Float64s(values)
	var sum float64
	for _, value := range values {
		sum += value
	}
	size := len(values)
	return Statistics{Average: sum / float64(size), Median: (values[(size-1)/2] + values[size/2]) / 2, Min: values[0], Max: values[size-1]}
}

func CalculateAnalytics(attempts []AttemptStat, questions []AnalyticsQuestion) Analytics {
	result := Analytics{Counts: map[string]int{"submitted": 0, "did_not_start": 0}, Questions: make([]QuestionStat, 0, len(questions))}
	var scores, percentages []float64
	for _, attempt := range attempts {
		if attempt.Status != "submitted" && attempt.Status != "did_not_start" {
			continue
		}
		result.Counts[attempt.Status]++
		percent := Percent(attempt.Score, attempt.MaxScore)
		scores = append(scores, float64(attempt.Score))
		percentages = append(percentages, percent)
		bucket := max(0, min(9, int(percent/10)))
		result.Distribution[bucket]++
	}
	result.Score, result.Percent = summarize(scores), summarize(percentages)
	for _, question := range questions {
		stat := QuestionStat{ID: question.ID, Text: question.Text, Options: make([]OptionStat, len(question.Options))}
		for index, option := range question.Options {
			stat.Options[index] = OptionStat{Index: index, Text: option}
		}
		var correct, unanswered int
		for _, attempt := range attempts {
			if attempt.Status != "submitted" && attempt.Status != "did_not_start" {
				continue
			}
			index, ok := attempt.Answers[question.ID]
			if !ok || index < 0 || index >= len(question.Options) {
				unanswered++
				continue
			}
			stat.Options[index].Count++
			if index == question.Correct {
				correct++
			}
		}
		stat.CorrectPercent = Percent(int64(correct), int64(len(scores)))
		stat.UnansweredPercent = Percent(int64(unanswered), int64(len(scores)))
		result.Questions = append(result.Questions, stat)
	}
	return result
}
