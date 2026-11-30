package service

import (
	"bytes"
	"encoding/csv"
	"strings"
	"testing"
	"time"
)

func TestWriteCSV(t *testing.T) {
	timestamp := time.Date(2026, 11, 30, 12, 0, 0, 0, time.FixedZone("offset", 3600))
	score, maximum := int64(1), int64(4)
	var participants []ExportParticipant
	for _, prefix := range []string{"=", "+", "-", "@", "\t", "\r"} {
		participants = append(participants, ExportParticipant{Name: prefix + "نام,\"test\"\nline", StudentID: prefix + "123", Status: "submitted", Score: &score, MaxScore: &maximum, StartedAt: &timestamp})
	}
	var buffer bytes.Buffer
	if err := WriteCSV(&buffer, participants); err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(buffer.Bytes(), []byte{0xef, 0xbb, 0xbf}) {
		t.Fatal("missing BOM")
	}
	records, err := csv.NewReader(strings.NewReader(buffer.String()[3:])).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(records[0], ",") != "name,student_id,status,score,max_score,percent,started_at,submitted_at" {
		t.Fatal(records[0])
	}
	for index, participant := range participants {
		row := records[index+1]
		if row[0] != "'"+participant.Name || row[1] != "'"+participant.StudentID || row[5] != "25.00" || row[6] != "2026-11-30T11:00:00Z" || row[7] != "" {
			t.Fatalf("row: %q", row)
		}
	}
	if got := CSVFilename("../آزمون\r\n\"", timestamp); got != "آزمون-2026-11-30.csv" {
		t.Fatal(got)
	}
}
