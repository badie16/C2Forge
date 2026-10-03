#!/bin/bash
echo "--- agents (avec IP) ---"
curl -sk https://localhost:8443/api/v1/agents
echo "--- metrics (extrait) ---"
curl -sk https://localhost:8443/metrics | grep -E "^c2forge_(agents_online|connections_total|tasks_total)"
