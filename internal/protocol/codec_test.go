package protocol

import (
	"encoding/json"
	"testing"
)

func testMessage() *Message {
	msg := New(TypeTaskAssign, "agent-1")
	msg.TaskID = "task-9"
	payload, _ := json.Marshal(TaskAssignPayload{TaskID: "task-9", Command: "ping"})
	msg.Payload = payload
	return msg
}

func TestProtoRoundTrip(t *testing.T) {
	orig := testMessage()
	data, err := ProtoCodec{}.Encode(orig)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	if len(data) == 0 || data[0] == '{' {
		t.Fatalf("expected binary frame, got %q", data)
	}
	decoded, err := ProtoCodec{}.Decode(data)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if decoded.Version != orig.Version || decoded.Type != orig.Type ||
		decoded.ID != orig.ID || decoded.AgentID != orig.AgentID ||
		decoded.TaskID != orig.TaskID || string(decoded.Payload) != string(orig.Payload) {
		t.Errorf("mismatch:\norig=%+v\ndecoded=%+v", orig, decoded)
	}
	if !decoded.Timestamp.Equal(orig.Timestamp) {
		t.Errorf("timestamp mismatch: %v vs %v", decoded.Timestamp, orig.Timestamp)
	}
}

func TestDecodeAutoSniffing(t *testing.T) {
	orig := testMessage()

	jsonData, _ := JSONCodec{}.Encode(orig)
	if m, err := DecodeAuto(jsonData); err != nil || m.ID != orig.ID {
		t.Errorf("auto JSON failed: %v", err)
	}

	protoData, _ := ProtoCodec{}.Encode(orig)
	if m, err := DecodeAuto(protoData); err != nil || m.ID != orig.ID {
		t.Errorf("auto protobuf failed: %v", err)
	}

	if _, err := DecodeAuto([]byte("   ")); err == nil {
		t.Error("expected error on empty frame")
	}
	if _, err := DecodeAuto([]byte{0x0a, 0x02, 0x08, 0x63}); err == nil {
		t.Error("expected version error on foreign protobuf frame")
	}
}

func TestProtoSmallerThanJSON(t *testing.T) {
	orig := testMessage()
	j, _ := JSONCodec{}.Encode(orig)
	p, _ := ProtoCodec{}.Encode(orig)
	t.Logf("json=%d bytes proto=%d bytes", len(j), len(p))
	if len(p) >= len(j) {
		t.Errorf("expected protobuf smaller than JSON (%d >= %d)", len(p), len(j))
	}
}
