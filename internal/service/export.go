package service

import (
	"encoding/csv"
	"io"
	"strconv"
	"strings"
	"time"
	"unicode"
)

type ExportParticipant struct {
	Name, StudentID, Status string
	Score, MaxScore         *int64
	StartedAt, SubmittedAt  *time.Time
}

func CSVFilename(title string, date time.Time) string {
	title = strings.Map(func(char rune) rune {
		if unicode.IsLetter(char) || unicode.IsDigit(char) || char == '-' || char == '_' {
			return char
		}
		return '_'
	}, title)
	title = strings.Trim(title, "_-")
	if title == "" {
		title = "exam"
	}
	chars := []rune(title)
	if len(chars) > 80 {
		title = string(chars[:80])
	}
	return title + "-" + date.UTC().Format("2006-01-02") + ".csv"
}

func WriteCSV(writer io.Writer, participants []ExportParticipant) error {
	rows := make([][]string, 0, len(participants))
	number := func(value *int64) string {
		if value == nil {
			return ""
		}
		return strconv.FormatInt(*value, 10)
	}
	date := func(value *time.Time) string {
		if value == nil {
			return ""
		}
		return value.UTC().Format(time.RFC3339Nano)
	}
	for _, participant := range participants {
		percent := ""
		if participant.Score != nil && participant.MaxScore != nil {
			percent = strconv.FormatFloat(Percent(*participant.Score, *participant.MaxScore), 'f', 2, 64)
		}
		cells := []string{participant.Name, participant.StudentID, participant.Status, number(participant.Score), number(participant.MaxScore), percent, date(participant.StartedAt), date(participant.SubmittedAt)}
		rows = append(rows, cells)
	}
	return writeCSVRows(writer, []string{"name", "student_id", "status", "score", "max_score", "percent", "started_at", "submitted_at"}, rows)
}

func WriteClassRosterCSV(writer io.Writer, students []ClassStudent) error {
	rows := make([][]string, 0, len(students))
	percent := func(value float64) string { return strconv.FormatFloat(value, 'f', 2, 64) }
	for _, student := range students {
		rows = append(rows, []string{student.Name, student.StudentID, student.MatchBasis, strconv.Itoa(student.ExamsTaken), strconv.Itoa(student.ExamsMissed), percent(student.AveragePercent), percent(student.BestPercent), percent(student.LatestPercent)})
	}
	return writeCSVRows(writer, []string{"name", "student_id", "match_basis", "exams_taken", "exams_missed", "average_percent", "best_percent", "latest_percent"}, rows)
}

func writeCSVRows(writer io.Writer, header []string, rows [][]string) error {
	if _, err := io.WriteString(writer, "\xEF\xBB\xBF"); err != nil {
		return err
	}
	output := csv.NewWriter(writer)
	if err := output.Write(header); err != nil {
		return err
	}
	for _, cells := range rows {
		for index, cell := range cells {
			if len(cell) > 0 && strings.ContainsRune("=+-@\t\r", rune(cell[0])) {
				cells[index] = "'" + cell
			}
		}
		if err := output.Write(cells); err != nil {
			return err
		}
	}
	output.Flush()
	return output.Error()
}
