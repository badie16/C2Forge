# Architecture C2Forge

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
                    JSON ou Protobuf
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

## Composants

| Package | Rôle |
|---|---|
| `cmd/server`, `cmd/agent`, `cmd/bench` | Points d'entrée |
| `internal/server` | Agent Manager (registre concurrent), task queue, API REST, dashboard, rate-limit, reaper |
| `internal/agent` | Boucle de vie : dial, register, heartbeat, exécution, reconnect avec backoff exponentiel |
| `internal/transport` | Interface `Transport` + implémentations TCP (framing longueur), WebSocket (+auth), HTTP |
| `internal/protocol` | Enveloppe versionnée + codecs JSON / Protobuf + auto-détection |
| `internal/tasks` | Registre whitelist extensible (`Register`), timeouts par tâche |
| `internal/storage` | Store en mémoire thread-safe (agents, tâches, résultats) |
| `internal/metrics` | Compteurs Prometheus (agents, tâches, latences) |
| `pkg/config` | Configuration YAML validée |
| `pkg/logging` | Logs structurés `slog` (text ou JSON) |

## Cycle de vie d'une tâche

1. Opérateur : `POST /api/v1/tasks` → tâche `queued`, `TasksTotal++`
2. Server → agent : `task_assign` via canal `Send` (ou file `taskQueue`)
3. Agent : exécution whitelist avec timeout → `task_result`
4. Server : stockage, `TasksSucceeded/Failed++`, `TaskDuration.Observe`, ACK renvoyé
5. Opérateur : `GET /api/v1/results`

## Concurrence

- Registre agents protégé par `sync.RWMutex`, un `chan` d'envoi par session
- `reaper` : expulse les agents sans heartbeat depuis `heartbeat_ttl_seconds`
- Rate-limit par IP à fenêtre fixe (429 au-delà de `rate_limit_per_minute`)
