package protocol

import (
	"encoding/json"
	"fmt"
	"time"
)

const Version = 1

type MessageType string

const (
	TypeRegister    MessageType = "register"
	TypeRegisterAck MessageType = "register_ack"
	TypeHeartbeat   MessageType = "heartbeat"
	TypeTaskAssign  MessageType = "task_assign"
	TypeTaskResult  MessageType = "task_result"
	TypeAck         MessageType = "ack"
	TypeError       MessageType = "error"
)

type Message struct {
	Version   int             `json:"version"`
	Type      MessageType     `json:"type"`
	ID        string          `json:"id"`
	Timestamp time.Time       `json:"timestamp"`
	AgentID   string          `json:"agent_id,omitempty"`
	TaskID    string          `json:"task_id,omitempty"`
	Payload   json.RawMessage `json:"payload,omitempty"`
}

type RegisterPayload struct {
	Hostname string `json:"hostname"`
	OS       string `json:"os"`
	Arch     string `json:"arch"`
	Version  string `json:"version"`
}

type HeartbeatPayload struct {
	Uptime   int64  `json:"uptime_seconds"`
	Hostname string `json:"hostname"`
	OS       string `json:"os"`
	Arch     string `json:"arch"`
	Version  string `json:"version"`
}

type TaskAssignPayload struct {
	TaskID    string            `json:"task_id"`
	Command   string            `json:"command"`
	Arguments map[string]string `json:"arguments,omitempty"`
	Timeout   int               `json:"timeout_seconds,omitempty"`
}

type TaskResultPayload struct {
	TaskID    string `json:"task_id"`
	AgentID   string `json:"agent_id"`
	Success   bool   `json:"success"`
	Output    string `json:"output"`
	Error     string `json:"error,omitempty"`
	Duration  int64  `json:"duration_ms"`
	Timestamp string `json:"timestamp"`
}

type AckPayload struct {
	MessageID string `json:"message_id"`
	Status    string `json:"status"`
}

type ErrorPayload struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func New(msgType MessageType, agentID string) *Message {
	return &Message{
		Version:   Version,
		Type:      msgType,
		ID:        generateID(),
		Timestamp: time.Now().UTC(),
		AgentID:   agentID,
	}
}

func (m *Message) Encode() ([]byte, error) {
	return json.Marshal(m)
}

func Decode(data []byte) (*Message, error) {
	var m Message
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("decode message: %w", err)
	}
	if m.Version != Version {
		return nil, fmt.Errorf("unsupported protocol version: %d (expected %d)", m.Version, Version)
	}
	return &m, nil
}

func generateID() string {
	return fmt.Sprintf("%d-%d", time.Now().UnixNano(), time.Now().UnixMicro()%1000)
}
