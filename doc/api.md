# API REST C2Forge

Base : `https://<host>:<port>` (TLS auto-signé en dev → `curl -k`).

## Endpoints

| Méthode | Endpoint | Description |
|---|---|---|
| `GET` | `/health` | `{"status":"ok"}` |
| `GET` | `/api/v1/agents` | Agents connus (id, hostname, os, arch, version, ip, online, last_seen) |
| `GET`/`POST` | `/api/v1/tasks` | Historique / assigner une tâche (202 + `{"task_id":...}`) |
| `GET` | `/api/v1/results` | Résultats (task_id, agent_id, success, output, duration_ms) |
| `GET` | `/api/v1/dashboard` | Dashboard web (auto-refresh 5 s) |
| `GET` | `/metrics` | Métriques Prometheus (si `metrics_enabled: true`) |
| `WS` | `/ws` | Canal agent (header `Authorization: Bearer <token>` requis) |

Le rate-limit (`rate_limit_per_minute`, par IP) répond `429 rate limit exceeded`.
`POST /tasks` vers un agent inconnu/hors-ligne répond `404`.

## Exemples

```bash
curl -k https://localhost:8443/api/v1/agents

curl -k -X POST https://localhost:8443/api/v1/tasks \
  -H "Content-Type: application/json" \
  -d '{"agent_id":"agent-123","command":"ping","arguments":{"target":"8.8.8.8","count":"2"}}'
# → {"task_id":"task-..."}

curl -k https://localhost:8443/api/v1/results
curl -k https://localhost:8443/metrics
```

## Tâches whitelist

`get_system_info`, `get_process_list`, `get_network_info`, `ping` (args `target`, `count`),
`health_check`. Toute autre commande est rejetée côté agent.
