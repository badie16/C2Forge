#!/bin/bash
# Build bench + 20 health_check tasks on the 1st online agent
set -e
cd /mnt/d/SecPro/C2Forge
/usr/local/go/bin/go build -o /tmp/c2bench ./cmd/bench && echo BENCH_BUILD_OK
AGENT=$(curl -sk https://localhost:8443/api/v1/agents | python3 -c "import json,sys; print([a for a in json.load(sys.stdin) if a['online']][0]['id'])")
echo "BENCH TARGET: $AGENT"
/tmp/c2bench -agent "$AGENT" -n 20 -c 4
