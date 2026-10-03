#!/bin/bash
# Test E2E C2Forge : assigne une tache ping a l'agent connecte puis lit le resultat
set -u
BASE=https://localhost:8443
echo "--- agents ---"
AGENTS=$(curl -sk "$BASE/api/v1/agents")
echo "$AGENTS"
AGENT_ID=$(echo "$AGENTS" | python3 -c "import json,sys; print(json.load(sys.stdin)[0]['id'])")
echo "AGENT: $AGENT_ID"
echo "--- POST task ping ---"
curl -sk -X POST "$BASE/api/v1/tasks" -H "Content-Type: application/json" -d "{\"agent_id\":\"$AGENT_ID\",\"command\":\"ping\",\"arguments\":{\"target\":\"8.8.8.8\",\"count\":\"2\"}}"
echo
echo "--- attente 10s execution agent ---"
sleep 10
echo "--- tasks ---"
curl -sk "$BASE/api/v1/tasks"
echo
echo "--- results ---"
curl -sk "$BASE/api/v1/results"
echo
