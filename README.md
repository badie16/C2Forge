# C2Forge

[![CI](https://img.shields.io/github/actions/workflow/status/c2forge/c2forge/ci.yml?branch=main&label=CI&logo=github)](.github/workflows/ci.yml)
[![Go](https://img.shields.io/badge/Go-1.22+-00ADD8?logo=go)](go.mod)
[![License](https://img.shields.io/badge/License-MIT-green.svg)](LICENSE)
[![Protocol](https://img.shields.io/badge/Protocol-v1%20JSON%2FProtobuf-blue)](doc/protocol.md)

Framework C2 Agent/Controller en Go — modulaire, multi-transport, sécurisé.
Conçu comme vitrine d'ingénierie : protocole versionné, transports
interchangeables, concurrence, métriques et benchmarks.

## Démarrage rapide

```bash
bash scripts/generate-certs.sh
go run ./cmd/server -config config.yaml   # terminal 1
go run ./cmd/agent -config agent.yaml     # terminal 2
# Dashboard : https://localhost:8443/api/v1/dashboard
```

```bash
curl -k -X POST https://localhost:8443/api/v1/tasks \
  -H "Content-Type: application/json" \
  -d '{"agent_id":"agent-123","command":"ping","arguments":{"target":"8.8.8.8"}}'
```

## Fonctionnalités

**Agent** : register (ID unique), heartbeat, infos système
(hostname/OS/arch/uptime/version), exécution whitelist
(`get_system_info`, `get_process_list`, `get_network_info`, `ping`, `health_check`),
résultats structurés, reconnect avec backoff exponentiel, logs `slog`.

**Controller** : registre concurrent d'agents (online/offline, IP, OS, version,
last-seen), file de tâches, stockage des résultats, **API REST**, dashboard web,
**rate-limit par IP (429)**, **métriques Prometheus** (`/metrics`).

**Communication** : enveloppe **versionnée (v1)**, **JSON ou Protobuf**
(auto-détecté, agents hétérogènes OK), auth Bearer, TLS 1.2+, ID unique par
tâche, **ACK** sur heartbeat/résultat, reaper des agents perdus.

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
                    JSON ou Protobuf
                           |
              +------------+------------+
              |                         |
        +-----v------+            +-----v------+
        |  Agent 1   |            |  Agent 2   |
        +------------+            +------------+
```

## Benchmarks

`go run ./cmd/bench -agent <id> -n 20 -c 4` — référence locale :
**≈ 69 tasks/s**, latence dispatch p50 51 ms / p99 92 ms, 20/20 E2E < 1 s.

## Documentation

- [Architecture](doc/architecture.md) · [Protocole](doc/protocol.md) ·
  [API REST](doc/api.md) · [Transports](doc/transports.md) · [Opérations](doc/operations.md)
- Schéma Protobuf : [proto/c2forge.proto](proto/c2forge.proto)

## Développement

```bash
go build ./... && go test ./... -race -cover
docker-compose up --build
```

Voir [doc/operations.md](doc/operations.md) pour tests, métriques et Docker.
