# C2Forge Operations

## Requirements

Go 1.22+, OpenSSL. Docker optional.

## Dev startup

```bash
bash scripts/generate-certs.sh
go run ./cmd/server -config config.yaml   # terminal 1
go run ./cmd/agent -config agent.yaml     # terminal 2 (+ N agents)
```

## Tests

```bash
go build ./...
go test ./... -race -cover
go vet ./...
golangci-lint run
```

Suites: unit (`protocol`, `tasks`), handlers + reaper (`server`),
automated E2E (`internal/server/e2e_test.go`: register → task →
result → ACK cycle, 429 rate limit, protobuf agent), manual script
(`scripts/e2e-test.sh`).

## Benchmark

```bash
go run ./cmd/bench -agent <id> -n 20 -c 4 [-cmd health_check]
```

Local reference numbers (20 tasks, concurrency 4):
throughput **~69 tasks/s**, dispatch latency avg 55 ms / p50 51 ms / p99 92 ms,
20/20 completed in < 1 s.

## Metrics

`metrics_enabled: true` exposes `/metrics`:
`c2forge_agents_online`, `c2forge_connections_total`, `c2forge_tasks_total`,
`c2forge_tasks_succeeded/failed`, `c2forge_task_duration_seconds`,
`c2forge_heartbeat_latency_seconds`.

## Docker

```bash
docker-compose up --build   # server + 2 agents
```

## Security

Rotate `auth_token` in production, mandatory TLS 1.2+, strict task
whitelist, rate limit enabled, timeouts on every network operation.
