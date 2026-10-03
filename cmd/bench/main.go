// Command bench mesure la latence et le debit du cycle task -> resultat C2Forge.
//
// Usage:
//
//	go run ./cmd/bench -server https://localhost:8443 -agent <agent-id> -n 20 -c 4
package main

import (
	"bytes"
	"crypto/tls"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"os"
	"sort"
	"sync"
	"time"
)

type taskResp struct {
	TaskID string `json:"task_id"`
}

type result struct {
	TaskID     string `json:"task_id"`
	AgentID    string `json:"agent_id"`
	Success    bool   `json:"success"`
	DurationMs int64  `json:"duration_ms"`
}

func main() {
	server := flag.String("server", "https://localhost:8443", "controller base URL")
	agent := flag.String("agent", "", "target agent id (required)")
	n := flag.Int("n", 20, "number of tasks to dispatch")
	c := flag.Int("c", 4, "dispatch concurrency")
	command := flag.String("cmd", "health_check", "task command to run")
	flag.Parse()

	if *agent == "" {
		fmt.Fprintln(os.Stderr, "missing -agent")
		os.Exit(1)
	}

	client := &http.Client{
		Timeout: 30 * time.Second,
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, // bench local uniquement
		},
	}

	// Phase 1 : dispatch concurrent, mesure latence d'envoi.
	type dispatch struct {
		taskID  string
		latency time.Duration
		err     error
	}
	jobs := make(chan int, *n)
	for i := 0; i < *n; i++ {
		jobs <- i
	}
	close(jobs)

	out := make(chan dispatch, *n)
	var wg sync.WaitGroup
	t0 := time.Now()
	for w := 0; w < *c; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range jobs {
				s := time.Now()
				body, _ := json.Marshal(map[string]any{
					"agent_id": *agent,
					"command":  *command,
				})
				resp, err := client.Post(*server+"/api/v1/tasks", "application/json", bytes.NewReader(body))
				lat := time.Since(s)
				if err != nil {
					out <- dispatch{err: err, latency: lat}
					continue
				}
				var tr taskResp
				derr := json.NewDecoder(resp.Body).Decode(&tr)
				resp.Body.Close()
				if derr != nil || resp.StatusCode != http.StatusAccepted {
					out <- dispatch{err: fmt.Errorf("dispatch status %d", resp.StatusCode), latency: lat}
					continue
				}
				out <- dispatch{taskID: tr.TaskID, latency: lat}
			}
		}()
	}
	wg.Wait()
	close(out)
	dispatchWall := time.Since(t0)

	var ids []string
	var latences []time.Duration
	fail := 0
	for d := range out {
		if d.err != nil {
			fail++
			continue
		}
		ids = append(ids, d.taskID)
		latences = append(latences, d.latency)
	}

	// Phase 2 : poll des resultats jusqu'a completion (timeout 60s).
	want := make(map[string]bool, len(ids))
	for _, id := range ids {
		want[id] = true
	}
	deadline := time.Now().Add(60 * time.Second)
	completed := 0
	var e2e time.Duration
	for len(want) > 0 && time.Now().Before(deadline) {
		time.Sleep(500 * time.Millisecond)
		resp, err := client.Get(*server + "/api/v1/results")
		if err != nil {
			continue
		}
		var all []result
		if err := json.NewDecoder(resp.Body).Decode(&all); err != nil {
			resp.Body.Close()
			continue
		}
		resp.Body.Close()
		for _, r := range all {
			if want[r.TaskID] {
				delete(want, r.TaskID)
				completed++
				if r.Success {
					e2e += time.Duration(r.DurationMs) * time.Millisecond
				}
			}
		}
	}
	totalWall := time.Since(t0)

	sort.Slice(latences, func(i, j int) bool { return latences[i] < latences[j] })
	p50, p99 := time.Duration(0), time.Duration(0)
	if len(latences) > 0 {
		p50 = latences[len(latences)/2]
		p99 = latences[int(float64(len(latences))*0.99)]
	}
	avg := time.Duration(0)
	for _, l := range latences {
		avg += l
	}
	if len(latences) > 0 {
		avg /= time.Duration(len(latences))
	}

	fmt.Printf("dispatch: n=%d ok=%d fail=%d concurrency=%d wall=%s debit=%.1f tasks/s\n",
		*n, len(ids), fail, *c, dispatchWall, float64(len(ids))/dispatchWall.Seconds())
	fmt.Printf("latence dispatch: avg=%s p50=%s p99=%s\n", avg, p50, p99)
	fmt.Printf("e2e: completed=%d/%d wall_total=%s exec_moyenne_agent=%s\n",
		completed, len(ids), totalWall, avgDur(e2e, completed))
	if len(want) > 0 {
		fmt.Printf("WARN: %d taches sans resultat (timeout)\n", len(want))
		os.Exit(1)
	}
}

func avgDur(total time.Duration, n int) time.Duration {
	if n == 0 {
		return 0
	}
	return total / time.Duration(n)
}
