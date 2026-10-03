# Transports C2Forge

L'interface `transport.Transport` (`Send` / `Receive` / `Close`) rend les
transports interchangeables via `transport:` dans la config agent.

| Transport | Bidirectionnel | Framing | Auth | Usage |
|---|---|---|---|---|
| `ws` (défaut) | Oui | trames WS binaires | header `Authorization` | Recommandé, testé E2E |
| `tcp` | Oui | longueur 4 octets big-endian + trame (max 8 Mo) | — | Léger, labo |
| `http` | Non (envoi seul) | POST JSON `/api/v1/messages` | header `Authorization` | Polling, réseaux contraints |

Le framing TCP à longueur préfixée (et non délimiteur `\n`) supporte les
trames protobuf binaires qui peuvent contenir `0x0A`.

TLS : `tls_enabled` + `tls_cert`/`tls_key` côté server ; l'agent bascule en
`wss` automatiquement. En dev, `tls_skip_verify: true` accepte le cert
auto-signé (`scripts/generate-certs.sh`).
