# C2Forge Protocol (v1)

## Envelope

```json
{
  "version": 1,
  "type": "task_assign",
  "id": "1234567890-123",
  "timestamp": "2026-10-02T22:45:59Z",
  "agent_id": "agent-123",
  "task_id": "task-456",
  "payload": { "...": "..." }
}
```

## Types

| Type | Meaning | Sender |
|---|---|---|
| `register` | Registration (`RegisterPayload`) | agent → server |
| `register_ack` | Acceptance | server → agent |
| `heartbeat` | Liveness (`HeartbeatPayload`) | agent → server |
| `task_assign` | Order (`TaskAssignPayload`) | server → agent |
| `task_result` | Result (`TaskResultPayload`) | agent → server |
| `ack` | Receipt confirmation (`AckPayload{message_id,status}`) | server → agent |
| `error` | Rejection (`ErrorPayload`) | server → agent |

The server sends an `ack` for every `heartbeat` and `task_result` received.

## Encodings

| Encoding | Agent config (`encoding`) | Use |
|---|---|---|
| `json` (default) | `encoding: json` | Debugging, `curl`, human-readable |
| `protobuf` | `encoding: protobuf` | Compact binary (~-40% vs measured JSON) |

The server **auto-detects** the format (`DecodeAuto`: `{` → JSON, otherwise
protobuf), so mixed agents can coexist. The payload stays raw JSON in both
cases (incremental migration). Reference schema: `proto/c2forge.proto`.
Implementation: `internal/protocol/codec.go` (descriptor built in code,
no `protoc` required).

## Versioning

`version` is checked on every decode; any version ≠ 1 is rejected with an
explicit error. For a v2: add the field, keep the v1 reader, then switch
the sender over.
