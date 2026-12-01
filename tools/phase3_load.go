package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"sort"
	"sync"
	"time"
)

type startResponse struct {
	Deadline   time.Time `json:"deadline"`
	ServerTime time.Time `json:"server_time"`
	Questions  []struct {
		ID      int64 `json:"id"`
		Options []struct {
			ID string `json:"id"`
		} `json:"options"`
	} `json:"questions"`
}

type measurement struct {
	samples []time.Duration
	errors  int
}

func main() {
	base := flag.String("url", "http://127.0.0.1:8080", "Local test server URL")
	code := flag.String("code", "", "Test exam code")
	students := flag.Int("students", 100, "Number of simulated students")
	duration := flag.Duration("duration", 5*time.Minute, "Maximum test attempt duration")
	crunch := flag.Bool("crunch", false, "Submit near the attempt deadline")
	flag.Parse()
	origin, err := url.Parse(*base)
	if err != nil || origin == nil || !(origin.Hostname() == "localhost" || origin.Hostname() == "127.0.0.1" || origin.Hostname() == "::1") || *code == "" || *students < 1 || *students > 500 || *duration <= 0 {
		fmt.Fprintln(os.Stderr, "Use a local test server, exam code, 1–500 students and positive duration")
		os.Exit(2)
	}
	var group sync.WaitGroup
	var mutex sync.Mutex
	metrics := map[string]*measurement{"join": {}, "start": {}, "answer": {}, "submit": {}}
	success := 0
	runID := time.Now().UnixNano()
	for index := 0; index < *students; index++ {
		group.Add(1)
		go func(index int) {
			defer group.Done()
			jar, _ := cookiejar.New(nil)
			client := &http.Client{Jar: jar, Timeout: 15 * time.Second}
			post := func(stage, path string, payload any, result any) bool {
				body, _ := json.Marshal(payload)
				begin := time.Now()
				response, err := client.Post(*base+"/api/exams/"+url.PathEscape(*code)+path, "application/json", bytes.NewReader(body))
				ok := err == nil
				if ok {
					defer response.Body.Close()
					ok = response.StatusCode >= 200 && response.StatusCode < 300
					if ok && result != nil {
						ok = json.NewDecoder(response.Body).Decode(result) == nil
					} else {
						_, _ = io.Copy(io.Discard, response.Body)
					}
				}
				mutex.Lock()
				metrics[stage].samples = append(metrics[stage].samples, time.Since(begin))
				if !ok {
					metrics[stage].errors++
				}
				mutex.Unlock()
				return ok
			}
			if !post("join", "/join", map[string]string{"first_name": fmt.Sprintf("Load%d-%d", runID, index), "last_name": "Student"}, nil) {
				return
			}
			var started startResponse
			if !post("start", "/start", struct{}{}, &started) {
				return
			}
			end := time.Now().Add(min(*duration, started.Deadline.Sub(started.ServerTime)))
			for _, question := range started.Questions {
				if len(question.Options) == 0 {
					continue
				}
				if !post("answer", "/answers", map[string]any{"question_id": question.ID, "option_id": question.Options[0].ID}, nil) {
					return
				}
			}
			if *crunch {
				if delay := time.Until(end) - 1500*time.Millisecond; delay > 0 {
					time.Sleep(delay)
				}
			}
			if post("submit", "/submit", struct{}{}, nil) {
				mutex.Lock()
				success++
				mutex.Unlock()
			}
		}(index)
	}
	group.Wait()
	fmt.Printf("Students: %d; successful: %d (%.1f%%); failed: %d\n", *students, success, float64(success)*100/float64(*students), *students-success)
	for _, stage := range []string{"join", "start", "answer", "submit"} {
		metric := metrics[stage]
		sort.Slice(metric.samples, func(left, right int) bool { return metric.samples[left] < metric.samples[right] })
		percentile := func(percent int) time.Duration {
			if len(metric.samples) == 0 {
				return 0
			}
			return metric.samples[(len(metric.samples)*percent+99)/100-1].Round(time.Millisecond)
		}
		fmt.Printf("%-6s requests=%d errors=%d p50=%s p95=%s\n", stage, len(metric.samples), metric.errors, percentile(50), percentile(95))
	}
	if success != *students {
		os.Exit(1)
	}
}
