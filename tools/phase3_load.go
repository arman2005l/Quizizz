package main

import (
	"bytes"
	"fmt"
	"net/http"
	"os"
	"sync"
)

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
			body := bytes.NewBufferString(fmt.Sprintf(`{"first_name":"Load%d","last_name":"Student"}`, i))
			req, _ := http.NewRequest("POST", os.Args[1]+"/api/exams/"+os.Args[2]+"/join", body)
			req.Header.Set("Content-Type", "application/json")
			res, err := http.DefaultClient.Do(req)
			if err != nil || (res.StatusCode != 201 && res.StatusCode != 409) {
				mu.Lock()
				failures++
				mu.Unlock()
			}
			if res != nil {
				res.Body.Close()
			}
		}(i)
	}
	wg.Wait()
	fmt.Printf("50 concurrent joins complete; failures=%d\n", failures)
}
