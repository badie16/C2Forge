#!/bin/bash
# Build + lance un 2e agent detache (setsid), binaire+log dans /tmp de WSL
set -e
cd /mnt/d/SecPro/C2Forge
/usr/local/go/bin/go build -o /tmp/c2agent ./cmd/agent
setsid /tmp/c2agent -config /mnt/d/SecPro/C2Forge/agent.yaml > /tmp/agent2.log 2>&1 < /dev/null &
echo "agent2 pid $!"
