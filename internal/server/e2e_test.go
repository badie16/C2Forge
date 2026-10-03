package server

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/badie16/c2forge/internal/protocol"
	"github.com/badie16/c2forge/internal/storage"
	"github.com/badie16/c2forge/pkg/config"
)

// startTestServer runs the controller on a random port (no TLS).
func startTestServer(t *testing.T) (*Server, *httptest.Server) {
	t.Helper()
	cfg := &config.Config{
		Role: "server",
		Server: config.Server{
			Host:          "127.0.0.1",
			Transport:     "ws",
			HeartbeatTTL:  60,
			TaskQueueSize: 100,
			RateLimit:     1000,
		},
		Security: config.Security{AuthToken: "e2e-token"},
	}
	s := New(cfg, nil, storage.New())
	ts := httptest.NewServer(s.routes())
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	t.Cleanup(ts.Close)
	go s.processTaskQueue(ctx)
	go s.reaper(ctx)
	return s, ts
}

func wsURL(t *testing.T, ts *httptest.Server) string {
	t.Helper()
	return "ws" + strings.TrimPrefix(ts.URL, "http") + "/ws"
}

func TestE2EAgentLifecycle(t *testing.T) {
	_, ts := startTestServer(t)

	// 1. WS connect with auth.
	header := http.Header{}
	header.Set("Authorization", "Bearer e2e-token")
	conn, _, err := websocket.DefaultDialer.Dial(wsURL(t, ts), header)
	if err != nil {
		t.Fatalf("ws dial: %v", err)
	}
	defer conn.Close()

	// 2. Register -> register_ack.
	payload, _ := json.Marshal(protocol.RegisterPayload{
		Hostname: "e2e-host", OS: "linux", Arch: "amd64", Version: "9.9.9",
	})
	reg := protocol.New(protocol.TypeRegister, "e2e-agent-1")
	reg.Payload = payload
	data, _ := reg.Encode()
	if err := conn.WriteMessage(websocket.BinaryMessage, data); err != nil {
		t.Fatalf("register send: %v", err)
	}
	if err := conn.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatalf("set deadline: %v", err)
	}
	_, ackData, err := conn.ReadMessage()
	if err != nil {
		t.Fatalf("register ack read: %v", err)
	}
	ackMsg, err := protocol.DecodeAuto(ackData)
	if err != nil || ackMsg.Type != protocol.TypeRegisterAck {
		t.Fatalf("expected register_ack, got %+v err=%v", ackMsg, err)
	}

	// 3. Assign via REST.
	taskBody, _ := json.Marshal(map[string]any{
		"agent_id": "e2e-agent-1",
		"command":  "health_check",
	})
	resp, err := http.Post(ts.URL+"/api/v1/tasks", "application/json", bytes.NewReader(taskBody))
	if err != nil {
		t.Fatalf("post task: %v", err)
	}
	var created map[string]string
	if err := json.NewDecoder(resp.Body).Decode(&created); err != nil {
		resp.Body.Close()
		t.Fatalf("decode task response: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("post task status = %d", resp.StatusCode)
	}
	taskID := created["task_id"]
	if taskID == "" {
		t.Fatal("empty task_id")
	}

	// 4. Receive task_assign on the WS.
	if err := conn.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatalf("set deadline: %v", err)
	}
	_, taskData, err := conn.ReadMessage()
	if err != nil {
		t.Fatalf("task_assign read: %v", err)
	}
	taskMsg, err := protocol.DecodeAuto(taskData)
	if err != nil || taskMsg.Type != protocol.TypeTaskAssign || taskMsg.TaskID != taskID {
		t.Fatalf("expected task_assign %s, got %+v err=%v", taskID, taskMsg, err)
	}

	// 5. Send result -> generic ACK expected.
	resultPayload, _ := json.Marshal(protocol.TaskResultPayload{
		TaskID: taskID, AgentID: "e2e-agent-1", Success: true,
		Output: "healthy", Duration: 3, Timestamp: time.Now().UTC().Format(time.RFC3339),
	})
	resMsg := protocol.New(protocol.TypeTaskResult, "e2e-agent-1")
	resMsg.TaskID = taskID
	resMsg.Payload = resultPayload
	resData, _ := resMsg.Encode()
	if err := conn.WriteMessage(websocket.BinaryMessage, resData); err != nil {
		t.Fatalf("result send: %v", err)
	}
	if err := conn.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatalf("set deadline: %v", err)
	}
	_, ackData2, err := conn.ReadMessage()
	if err != nil {
		t.Fatalf("ack read: %v", err)
	}
	ack2, err := protocol.DecodeAuto(ackData2)
	if err != nil || ack2.Type != protocol.TypeAck {
		t.Fatalf("expected ack, got %+v err=%v", ack2, err)
	}
	var ackPayload protocol.AckPayload
	if err := json.Unmarshal(ack2.Payload, &ackPayload); err != nil {
		t.Fatalf("decode ack payload: %v", err)
	}
	if ackPayload.MessageID != resMsg.ID {
		t.Errorf("ack message_id = %q, want %q", ackPayload.MessageID, resMsg.ID)
	}

	// 6. REST check: results, tasks, agents (IP captured).
	deadline := time.Now().Add(5 * time.Second)
	for {
		r := tsGet(t, ts.URL+"/api/v1/results")
		var results []map[string]any
		if err := json.Unmarshal(r, &results); err != nil {
			time.Sleep(100 * time.Millisecond)
			continue
		}
		found := false
		for _, x := range results {
			if x["task_id"] == taskID && x["success"] == true {
				found = true
			}
		}
		if found {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("result %s not stored: %s", taskID, r)
		}
		time.Sleep(100 * time.Millisecond)
	}

	agentsRaw := tsGet(t, ts.URL+"/api/v1/agents")
	var agents []map[string]any
	if err := json.Unmarshal(agentsRaw, &agents); err != nil {
		t.Fatalf("decode agents: %v", err)
	}
	if len(agents) != 1 {
		t.Fatalf("agents = %s", agentsRaw)
	}
	if agents[0]["id"] != "e2e-agent-1" {
		t.Errorf("agent id = %v", agents[0]["id"])
	}
	if ip, _ := agents[0]["ip"].(string); ip == "" {
		t.Error("agent IP not captured")
	}
}

func TestE2ERateLimit(t *testing.T) {
	cfg := &config.Config{
		Role: "server",
		Server: config.Server{
			Host: "127.0.0.1", Transport: "ws", HeartbeatTTL: 60,
			TaskQueueSize: 10, RateLimit: 2,
		},
		Security: config.Security{AuthToken: "e2e-token"},
	}
	s := New(cfg, nil, storage.New())
	ts := httptest.NewServer(s.routes())
	defer ts.Close()

	statuses := make([]int, 0, 4)
	for i := 0; i < 4; i++ {
		resp, err := http.Get(ts.URL + "/health")
		if err != nil {
			t.Fatalf("get health: %v", err)
		}
		statuses = append(statuses, resp.StatusCode)
		resp.Body.Close()
	}
	saw429 := false
	for _, st := range statuses {
		if st == http.StatusTooManyRequests {
			saw429 = true
		}
	}
	if !saw429 {
		t.Errorf("expected 429 with limit=2 over 4 requests, got %v", statuses)
	}
}

func TestE2EProtobufAgent(t *testing.T) {
	_, ts := startTestServer(t)

	header := http.Header{}
	header.Set("Authorization", "Bearer e2e-token")
	conn, _, err := websocket.DefaultDialer.Dial(wsURL(t, ts), header)
	if err != nil {
		t.Fatalf("ws dial: %v", err)
	}
	defer conn.Close()

	// Register encode en protobuf binaire.
	payload, _ := json.Marshal(protocol.RegisterPayload{
		Hostname: "proto-host", OS: "linux", Arch: "arm64", Version: "1.0.0",
	})
	reg := protocol.New(protocol.TypeRegister, "proto-agent-1")
	reg.Payload = payload
	data, err := protocol.EncodeWith(reg, protocol.EncodingProtobuf)
	if err != nil {
		t.Fatalf("proto encode: %v", err)
	}
	if err := conn.WriteMessage(websocket.BinaryMessage, data); err != nil {
		t.Fatalf("register send: %v", err)
	}
	if err := conn.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatalf("set deadline: %v", err)
	}
	_, ackData, err := conn.ReadMessage()
	if err != nil {
		t.Fatalf("register ack read: %v", err)
	}
	// The server answers in JSON but DecodeAuto handles both.
	ackMsg, err := protocol.DecodeAuto(ackData)
	if err != nil || ackMsg.Type != protocol.TypeRegisterAck {
		t.Fatalf("expected register_ack, got %+v err=%v", ackMsg, err)
	}

	agentsRaw := tsGet(t, ts.URL+"/api/v1/agents")
	if !strings.Contains(string(agentsRaw), "proto-agent-1") {
		t.Errorf("protobuf agent not listed: %s", agentsRaw)
	}
}

func tsGet(t *testing.T, url string) []byte {
	t.Helper()
	resp, err := http.Get(url)
	if err != nil {
		t.Fatalf("GET %s: %v", url, err)
	}
	defer resp.Body.Close()
	var buf bytes.Buffer
	if _, err := buf.ReadFrom(resp.Body); err != nil {
		t.Fatalf("GET %s read: %v", url, err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET %s status = %d", url, resp.StatusCode)
	}
	return buf.Bytes()
}
