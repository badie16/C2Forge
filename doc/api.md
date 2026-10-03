# C2Forge REST API

Base: `https://<host>:<port>` (self-signed TLS in dev → `curl -k`).

## Endpoints

| Method | Endpoint | Description |
|---|---|---|
| `GET` | `/health` | `{"status":"ok"}` |
| `GET` | `/api/v1/agents` | Known agents (id, hostname, os, arch, version, ip, online, last_seen) |
| `GET`/`POST` | `/api/v1/tasks` | History / assign a task (202 + `{"task_id":...}`) |
| `GET` | `/api/v1/results` | Results (task_id, agent_id, success, output, duration_ms) |
| `GET` | `/api/v1/dashboard` | Web dashboard (5 s auto-refresh) |
| `GET` | `/metrics` | Prometheus metrics (if `metrics_enabled: true`) |
| `WS` | `/ws` | Agent channel (`Authorization: Bearer <token>` header required) |

Rate limiting (`rate_limit_per_minute`, per IP) answers `429 rate limit exceeded`.
`POST /tasks` to an unknown/offline agent answers `404`.

## Examples

```bash
curl -k https://localhost:8443/api/v1/agents

curl -k -X POST https://localhost:8443/api/v1/tasks \
  -H "Content-Type: application/json" \
  -d '{"agent_id":"agent-123","command":"ping","arguments":{"target":"8.8.8.8","count":"2"}}'
# → {"task_id":"task-..."}

curl -k https://localhost:8443/api/v1/results
curl -k https://localhost:8443/metrics
```

## Whitelisted tasks

`get_system_info`, `get_process_list`, `get_network_info`, `ping` (`target`, `count` args),
`health_check`. Any other command is rejected on the agent side.
