package protocol

import (
	"encoding/json"
	"testing"
	"time"
)

func TestMessageEncodeDecode(t *testing.T) {
	msg := New(TypeHeartbeat, "agent-1")
	msg.TaskID = "task-42"
	payload, _ := json.Marshal(HeartbeatPayload{Uptime: 123, Hostname: "test"})
	msg.Payload = payload

	data, err := msg.Encode()
	if err != nil {
		t.Fatalf("encode: %v", err)
	}

	decoded, err := Decode(data)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}

	if decoded.Version != Version {
		t.Errorf("version = %d, want %d", decoded.Version, Version)
	}
	if decoded.Type != TypeHeartbeat {
		t.Errorf("type = %s, want %s", decoded.Type, TypeHeartbeat)
	}
	if decoded.AgentID != "agent-1" {
		t.Errorf("agentID = %s, want agent-1", decoded.AgentID)
	}
	if decoded.TaskID != "task-42" {
		t.Errorf("taskID = %s, want task-42", decoded.TaskID)
	}
}

func TestDecodeInvalidVersion(t *testing.T) {
	msg := Message{
		Version:   999,
		Type:      TypeHeartbeat,
		ID:        "test",
		Timestamp: time.Now(),
	}
	data, _ := json.Marshal(msg)
	_, err := Decode(data)
	if err == nil {
		t.Fatal("expected error for invalid version")
	}
}

func TestDecodeInvalidJSON(t *testing.T) {
	_, err := Decode([]byte("not json"))
	if err == nil {
		t.Fatal("expected error for invalid JSON")
	}
}

func TestTaskResultPayload(t *testing.T) {
	result := TaskResultPayload{
		TaskID:    "task-1",
		AgentID:   "agent-1",
		Success:   true,
		Output:    "ok",
		Duration:  42,
		Timestamp: time.Now().UTC().Format(time.RFC3339),
	}
	data, _ := json.Marshal(result)

	var decoded TaskResultPayload
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if !decoded.Success || decoded.Duration != 42 {
		t.Errorf("unexpected result: %+v", decoded)
	}
}
