package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"os"
	"sync"
)

type startResponse struct {
	Questions []struct {
		ID      int64 `json:"id"`
		Options []struct {
			ID string `json:"id"`
		} `json:"options"`
	} `json:"questions"`
}

func main() {
	if len(os.Args) != 3 {
		panic("usage: phase3_load URL CODE")
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	failures := 0
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			jar, _ := cookiejar.New(nil)
			client := &http.Client{Jar: jar}
			post := func(path, body string) (*http.Response, error) {
				req, err := http.NewRequest("POST", os.Args[1]+path, bytes.NewBufferString(body))
				if err != nil {
					return nil, err
				}
				req.Header.Set("Content-Type", "application/json")
				return client.Do(req)
			}
			res, err := post("/api/exams/"+os.Args[2]+"/join", fmt.Sprintf(`{"first_name":"Load%d","last_name":"Student"}`, i))
			if err == nil {
				io.Copy(io.Discard, res.Body)
				res.Body.Close()
			}
			if err != nil || res.StatusCode != 201 {
				mu.Lock()
				failures++
				mu.Unlock()
				return
			}
			res, err = post("/api/exams/"+os.Args[2]+"/start", `{}`)
			if err != nil {
				mu.Lock()
				failures++
				mu.Unlock()
				return
			}
			var started startResponse
			err = json.NewDecoder(res.Body).Decode(&started)
			res.Body.Close()
			if err != nil {
				mu.Lock()
				failures++
				mu.Unlock()
				return
			}
			for _, q := range started.Questions {
				if len(q.Options) == 0 {
					continue
				}
				res, err = post("/api/exams/"+os.Args[2]+"/answers", fmt.Sprintf(`{"question_id":%d,"option_id":%q}`, q.ID, q.Options[0].ID))
				if err == nil {
					res.Body.Close()
				}
			}
			res, err = post("/api/exams/"+os.Args[2]+"/submit", `{}`)
			if err == nil {
				res.Body.Close()
			} else {
				mu.Lock()
				failures++
				mu.Unlock()
			}
		}(i)
	}
	wg.Wait()
	fmt.Printf("50 concurrent joins complete; failures=%d\n", failures)
}
