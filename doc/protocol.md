# Protocole C2Forge (v1)

## Enveloppe

```json
{
  "version": 1,
  "type": "task_assign",
  "id": "1234567890-123",
  "timestamp": "2026-10-02T22:45:59Z",
  "agent_id": "agent-123",
  "task_id": "task-456",
  "payload": { "...": "..." }
}
```

## Types

| Type | Sens | Émetteur |
|---|---|---|
| `register` | Enregistrement (`RegisterPayload`) | agent → server |
| `register_ack` | Acceptation | server → agent |
| `heartbeat` | Vie (`HeartbeatPayload`) | agent → server |
| `task_assign` | Ordre (`TaskAssignPayload`) | server → agent |
| `task_result` | Résultat (`TaskResultPayload`) | agent → server |
| `ack` | Confirmation (`AckPayload{message_id,status}`) | server → agent |
| `error` | Rejet (`ErrorPayload`) | server → agent |

Le serveur envoie un `ack` pour chaque `heartbeat` et `task_result` reçu.

## Encodages

| Encodage | Config agent (`encoding`) | Usage |
|---|---|---|
| `json` (défaut) | `encoding: json` | Debug, `curl`, lisible |
| `protobuf` | `encoding: protobuf` | Binaire compact (~-40 % vs JSON mesuré) |

Le serveur **auto-détecte** le format (`DecodeAuto` : `{` → JSON, sinon protobuf),
donc des agents hétérogènes cohabitent. Le payload reste du JSON brut dans
les deux cas (migration incrémentale). Schéma de référence : `proto/c2forge.proto`.
Implémentation : `internal/protocol/codec.go` (descripteur construit en code,
aucun `protoc` requis).

## Versioning

`version` est vérifié à chaque décodage ; toute version ≠ 1 est rejetée
avec erreur explicite. Pour une v2 : ajouter le champ, garder le lecteur v1,
puis basculer l'émetteur.
