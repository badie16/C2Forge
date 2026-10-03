# C2Forge

[![CI](https://img.shields.io/github/actions/workflow/status/badie16/c2forge/ci.yml?branch=main&label=CI&logo=github)](.github/workflows/ci.yml)
[![Go](https://img.shields.io/badge/Go-1.22+-00ADD8?logo=go)](go.mod)
[![License](https://img.shields.io/badge/License-MIT-green.svg)](LICENSE)
[![Protocol](https://img.shields.io/badge/Protocol-v1%20JSON%2FProtobuf-blue)](doc/protocol.md)

C2 agent/controller framework written in Go with a modular architecture, multiple transport options, secure communication, concurrency support, metrics and benchmarking.

## Quick Start

Generate the certificates and start the controller and agent:

```bash
bash scripts/generate-certs.sh

# Terminal 1
go run ./cmd/server -config config.yaml

# Terminal 2
go run ./cmd/agent -config agent.yaml
```

Dashboard:

```text
https://localhost:8443/api/v1/dashboard
```

Create a task through the REST API:

```bash
curl -k -X POST https://localhost:8443/api/v1/tasks \
  -H "Content-Type: application/json" \
  -d '{"agent_id":"agent-123","command":"ping","arguments":{"target":"8.8.8.8"}}'
```

## Features

### Agent

- Unique agent registration
- Heartbeat mechanism
- System information collection:
  - Hostname
  - OS and architecture
  - Uptime
  - Agent version
- Whitelisted commands:
  - `get_system_info`
  - `get_process_list`
  - `get_network_info`
  - `ping`
  - `health_check`
- Structured task results
- Automatic reconnection with exponential backoff
- Structured logging with `slog`

### Controller

- Concurrent agent registry
- Online/offline agent tracking
- IP, OS, version and last-seen information
- Task queue and result storage
- REST API
- Web dashboard
- Per-IP rate limiting with HTTP `429`
- Prometheus metrics through `/metrics`

### Communication

- Versioned v1 protocol
- JSON and Protobuf support
- Automatic message format detection
- Mixed JSON/Protobuf agents
- Bearer token authentication
- TLS 1.2+
- Unique task IDs
- Heartbeat and result acknowledgements
- Automatic cleanup of disconnected agents

## Architecture

```text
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
                   JSON / Protobuf
                          |
             +------------+------------+
             |                         |
       +-----v------+            +-----v------+
       |  Agent 1   |            |  Agent 2   |
       +------------+            +------------+
```

## Benchmarks

Run the benchmark tool:

```bash
go run ./cmd/bench -agent <id> -n 20 -c 4
```

Local reference results:

| Metric | Result |
| --- | ---: |
| Throughput | ~69 tasks/s |
| Dispatch latency p50 | 51 ms |
| Dispatch latency p99 | 92 ms |
| E2E under 1 second | 20/20 |

Results depend on the machine, network and configuration used during testing.

## Documentation

- [Architecture](doc/architecture.md)
- [Protocol](doc/protocol.md)
- [REST API](doc/api.md)
- [Transports](doc/transports.md)
- [Operations](doc/operations.md)
- [Protobuf schema](proto/c2forge.proto)

## Development

Build and test:

```bash
go build ./...
go test ./... -race -cover
```

Run with Docker:

```bash
docker-compose up --build
```

See [doc/operations.md](doc/operations.md) for additional information about testing, metrics and Docker.

## License

This project is licensed under the [MIT License](LICENSE).