#!/bin/bash
echo "--- agent2 log ---"
cat /tmp/agent2.log
echo "--- agents ---"
curl -sk https://localhost:8443/api/v1/agents | python3 -c "import json,sys; [print(a['id'], a['hostname'], a['online']) for a in json.load(sys.stdin)]"
