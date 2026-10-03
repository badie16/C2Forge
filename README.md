# C2Forge

[![CI](https://img.shields.io/github/actions/workflow/status/badie16/c2forge/ci.yml?branch=main&label=CI&logo=github)](.github/workflows/ci.yml)
[![Go](https://img.shields.io/badge/Go-1.22+-00ADD8?logo=go)](go.mod)
[![License](https://img.shields.io/badge/License-MIT-green.svg)](LICENSE)
[![Protocol](https://img.shields.io/badge/Protocol-v1%20JSON%2FProtobuf-blue)](doc/protocol.md)

C2 agent/controller framework in Go — modular, multi-transport, secure.
Built as an engineering showcase: versioned protocol, swappable transports,
concurrency, metrics and benchmarks.

## Quickstart

```bash
bash scripts/generate-certs.sh
go run ./cmd/server -config config.yaml   # terminal 1
go run ./cmd/agent -config agent.yaml     # terminal 2
# Dashboard: https://localhost:8443/api/v1/dashboard
```

```bash
curl -k -X POST https://localhost:8443/api/v1/tasks \
  -H "Content-Type: application/json" \
  -d '{"agent_id":"agent-123","command":"ping","arguments":{"target":"8.8.8.8"}}'
```

## Features

**Agent**: registration (unique ID), heartbeat, system info
(hostname/OS/arch/uptime/version), whitelist execution
(`get_system_info`, `get_process_list`, `get_network_info`, `ping`, `health_check`),
structured results, reconnect with exponential backoff, `slog` logs.

**Controller**: concurrent agent registry (online/offline, IP, OS, version,
last-seen), task queue, result storage, **REST API**, web dashboard,
**per-IP rate limiting (429)**, **Prometheus metrics** (`/metrics`).

**Communication**: **versioned (v1)** envelope, **JSON or Protobuf**
(auto-detected, mixed agents OK), Bearer auth, TLS 1.2+, unique ID per
task, **ACKs** on heartbeat/result, reaper for lost agents.

## Architecture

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
        +------------+            +------------+
```

## Benchmarks

`go run ./cmd/bench -agent <id> -n 20 -c 4` — local reference:
**~69 tasks/s**, dispatch latency p50 51 ms / p99 92 ms, 20/20 E2E < 1 s.

## Documentation

- [Architecture](doc/architecture.md) · [Protocol](doc/protocol.md) ·
  [REST API](doc/api.md) · [Transports](doc/transports.md) · [Operations](doc/operations.md)
- Protobuf schema: [proto/c2forge.proto](proto/c2forge.proto)

## Development

```bash
go build ./... && go test ./... -race -cover
docker-compose up --build
```

See [doc/operations.md](doc/operations.md) for tests, metrics and Docker.
