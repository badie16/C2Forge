# Opérations C2Forge

## Prérequis

Go 1.22+, OpenSSL. Docker optionnel.

## Démarrage dev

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

Suites : unitaires (`protocol`, `tasks`), handlers + reaper (`server`),
E2E automatisé (`internal/server/e2e_test.go` : cycle register → task →
résultat → ACK, rate-limit 429, agent protobuf), script manuel
(`scripts/e2e-test.sh`).

## Benchmark

```bash
go run ./cmd/bench -agent <id> -n 20 -c 4 [-cmd health_check]
```

Mesures locales de référence (20 tâches, concurrence 4) :
débit **≈ 69 tasks/s**, latence dispatch avg 55 ms / p50 51 ms / p99 92 ms,
20/20 complétées en < 1 s.

## Métriques

`metrics_enabled: true` expose `/metrics` :
`c2forge_agents_online`, `c2forge_connections_total`, `c2forge_tasks_total`,
`c2forge_tasks_succeeded/failed`, `c2forge_task_duration_seconds`,
`c2forge_heartbeat_latency_seconds`.

## Docker

```bash
docker-compose up --build   # server + 2 agents
```

## Sécurité

Changer `auth_token` en production, TLS 1.2+ obligatoire, whitelist stricte
des tâches, rate-limit activé, timeouts sur toutes les opérations réseau.
