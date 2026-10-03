# C2Forge Architecture

```
                +----------------------+
                |      Controller      |
                |----------------------|
                | REST API             |
                | Agent Manager        |
                | Task Queue           |
                | Result Storage       |
                +----------+-----------+
                           |
                    TLS / HTTP / WS
                    JSON or Protobuf
                           |
              +------------+------------+
              |                         |
        +-----v------+            +-----v------+
        |  Agent 1   |            |  Agent 2   |
        |------------|            |------------|
        | Heartbeat  |            | Heartbeat  |
        | Tasks      |            | Tasks      |
        | System Info|            | System Info|
        +------------+            +------------+
```

## Components

| Package | Role |
|---|---|
| `cmd/server`, `cmd/agent`, `cmd/bench` | Entry points |
| `internal/server` | Agent manager (concurrent registry), task queue, REST API, dashboard, rate limit, reaper |
| `internal/agent` | Lifecycle loop: dial, register, heartbeat, execution, reconnect with exponential backoff |
| `internal/transport` | `Transport` interface + TCP (length framing), WebSocket (+auth), HTTP implementations |
| `internal/protocol` | Versioned envelope + JSON / Protobuf codecs + auto-detection |
| `internal/tasks` | Extensible whitelist registry (`Register`), per-task timeouts |
| `internal/storage` | Thread-safe in-memory store (agents, tasks, results) |
| `internal/metrics` | Prometheus counters (agents, tasks, latencies) |
| `pkg/config` | Validated YAML configuration |
| `pkg/logging` | Structured `slog` logs (text or JSON) |

## Task lifecycle

1. Operator: `POST /api/v1/tasks` → task `queued`, `TasksTotal++`
2. Server → agent: `task_assign` via `Send` channel (or `taskQueue`)
3. Agent: whitelist execution with timeout → `task_result`
4. Server: storage, `TasksSucceeded/Failed++`, `TaskDuration.Observe`, ACK sent back
5. Operator: `GET /api/v1/results`

## Concurrency

- Agent registry guarded by `sync.RWMutex`, one send `chan` per session
- `reaper`: evicts agents with no heartbeat for `heartbeat_ttl_seconds`
- Fixed-window per-IP rate limiting (429 beyond `rate_limit_per_minute`)
