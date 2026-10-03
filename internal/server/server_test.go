package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/badie16/c2forge/internal/protocol"
	"github.com/badie16/c2forge/internal/storage"
	"github.com/badie16/c2forge/pkg/config"
)

func testConfig() *config.Config {
	return &config.Config{
		Role: "server",
		Server: config.Server{
			Host:          "127.0.0.1",
			Port:          0,
			Transport:     "ws",
			HeartbeatTTL:  60,
			TaskQueueSize: 100,
		},
		Security: config.Security{AuthToken: "test-token"},
	}
}

func TestHandleAgentsEmpty(t *testing.T) {
	s := New(testConfig(), nil, storage.New())
	req := httptest.NewRequest(http.MethodGet, "/api/v1/agents", nil)
	w := httptest.NewRecorder()
	s.handleAgents(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("status = %d, want 200", w.Code)
	}
}

func TestHandleTasksMethodNotAllowed(t *testing.T) {
	s := New(testConfig(), nil, storage.New())
	req := httptest.NewRequest(http.MethodPut, "/api/v1/tasks", nil)
	w := httptest.NewRecorder()
	s.handleTasks(w, req)
	if w.Code != http.StatusMethodNotAllowed {
		t.Errorf("status = %d, want 405", w.Code)
	}
}

func TestHandleTasksAgentOffline(t *testing.T) {
	s := New(testConfig(), nil, storage.New())
	body := `{"agent_id":"nonexistent","command":"ping"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/tasks", strings.NewReader(body))
	w := httptest.NewRecorder()
	s.handleTasks(w, req)
	if w.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", w.Code)
	}
}

func TestHandleHealth(t *testing.T) {
	s := New(testConfig(), nil, storage.New())
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	w := httptest.NewRecorder()
	s.handleHealth(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("status = %d, want 200", w.Code)
	}
	if !strings.Contains(w.Body.String(), "ok") {
		t.Errorf("body = %q, want contains 'ok'", w.Body.String())
	}
}

type failingResponseWriter struct{}

func (f *failingResponseWriter) Header() http.Header {
	return make(http.Header)
}

func (f *failingResponseWriter) Write([]byte) (int, error) {
	return 0, errors.New("write failed")
}

func (f *failingResponseWriter) WriteHeader(int) {}

func TestHandleHealthEncodeError(t *testing.T) {
	s := New(testConfig(), nil, storage.New())
	req := httptest.NewRequest(http.MethodGet, "/health", nil)

	s.handleHealth(&failingResponseWriter{}, req)
}

func TestHandleDashboard(t *testing.T) {
	s := New(testConfig(), nil, storage.New())
	req := httptest.NewRequest(http.MethodGet, "/api/v1/dashboard", nil)
	w := httptest.NewRecorder()
	s.handleDashboard(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("status = %d, want 200", w.Code)
	}
	if !strings.Contains(w.Body.String(), "C2Forge") {
		t.Errorf("body missing dashboard title")
	}
}

func TestStorageIntegration(t *testing.T) {
	store := storage.New()
	store.AddAgent(storage.Agent{ID: "a1", Hostname: "host1", Online: true})
	store.AddTask(storage.Task{ID: "t1", AgentID: "a1", Command: "ping", Status: "queued"})
	store.AddResult(storage.Result{TaskID: "t1", AgentID: "a1", Success: true, Output: "pong"})

	agents := store.GetAgents()
	if len(agents) != 1 || agents[0].ID != "a1" {
		t.Errorf("agents = %v", agents)
	}
	tasks := store.GetTasks()
	if len(tasks) != 1 || tasks[0].Status != "queued" {
		t.Errorf("tasks = %v", tasks)
	}
	results := store.GetResults()
	if len(results) != 1 || !results[0].Success {
		t.Errorf("results = %v", results)
	}
}

func TestTaskResultFlow(t *testing.T) {
	store := storage.New()
	s := New(testConfig(), nil, store)

	s.mu.Lock()
	s.agents["agent-1"] = &AgentSession{
		ID:     "agent-1",
		Online: true,
		Send:   make(chan *protocol.Message, 10),
	}
	s.mu.Unlock()

	result := protocol.TaskResultPayload{
		TaskID:   "task-1",
		AgentID:  "agent-1",
		Success:  true,
		Output:   "ok",
		Duration: 10,
	}
	payload, _ := json.Marshal(result)
	msg := protocol.New(protocol.TypeTaskResult, "agent-1")
	msg.TaskID = "task-1"
	msg.Payload = payload

	s.handleTaskResult(msg)

	results := store.GetResults()
	if len(results) != 1 || results[0].TaskID != "task-1" {
		t.Errorf("results = %v", results)
	}
}

func TestSetOffline(t *testing.T) {
	store := storage.New()
	s := New(testConfig(), nil, store)

	s.mu.Lock()
	s.agents["agent-1"] = &AgentSession{
		ID:     "agent-1",
		Online: true,
		Send:   make(chan *protocol.Message, 10),
	}
	s.mu.Unlock()

	s.setOffline("agent-1")

	s.mu.RLock()
	_, exists := s.agents["agent-1"]
	s.mu.RUnlock()
	if exists {
		t.Error("agent should be removed after setOffline")
	}

	agents := store.GetAgents()
	for _, a := range agents {
		if a.ID == "agent-1" && a.Online {
			t.Error("agent should be marked offline in storage")
		}
	}
}

func TestReaperMarksStaleAgentsOffline(t *testing.T) {
	store := storage.New()
	cfg := testConfig()
	cfg.Server.HeartbeatTTL = 1
	s := New(cfg, nil, store)

	s.mu.Lock()
	s.agents["stale-agent"] = &AgentSession{
		ID:       "stale-agent",
		Online:   true,
		LastSeen: time.Now().Add(-2 * time.Minute),
		Send:     make(chan *protocol.Message, 10),
	}
	s.mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	go s.reaper(ctx)

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		s.mu.RLock()
		_, exists := s.agents["stale-agent"]
		s.mu.RUnlock()
		if !exists {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Error("stale agent should be reaped")
}
