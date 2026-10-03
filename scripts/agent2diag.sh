#!/bin/bash
# Diagnostique agent2 : build + run 8s en avant-plan, capture tout dans /tmp/agent2-err.log
cd /mnt/d/SecPro/C2Forge
/usr/local/go/bin/go build -o /tmp/c2agent ./cmd/agent && echo BUILD_OK
ls -la /tmp/c2agent
timeout 8 /tmp/c2agent -config /mnt/d/SecPro/C2Forge/agent.yaml > /tmp/agent2-err.log 2>&1
echo "exit=$?"
echo "--- log ---"
cat /tmp/agent2-err.log
