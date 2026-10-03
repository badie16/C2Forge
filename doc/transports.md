# C2Forge Transports

The `transport.Transport` interface (`Send` / `Receive` / `Close`) makes
transports swappable via `transport:` in the agent config.

| Transport | Bidirectional | Framing | Auth | Use |
|---|---|---|---|---|
| `ws` (default) | Yes | binary WS frames | `Authorization` header | Recommended, E2E-tested |
| `tcp` | Yes | 4-byte big-endian length + raw frame (max 8 MB) | — | Lightweight, lab use |
| `http` | No (send only) | JSON POST to `/api/v1/messages` | `Authorization` header | Polling, constrained networks |

Length-prefixed TCP framing (instead of a `\n` delimiter) supports binary
protobuf frames, which may contain `0x0A` bytes.

TLS: `tls_enabled` + `tls_cert`/`tls_key` on the server side; the agent
switches to `wss` automatically. In dev, `tls_skip_verify: true` accepts the
self-signed certificate (`scripts/generate-certs.sh`).
