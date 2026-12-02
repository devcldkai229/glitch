#!/bin/sh
# Forms the local cache cluster once (3 masters + 3 replicas). Idempotent:
# exits when the cluster already reports cluster_state:ok with all slots.
# Nodes are addressed by container name on the docker network.
set -eu
FIRST=glitch-redis-cache-1
ready() {
  redis-cli -h "$FIRST" -p 7001 cluster info 2>/dev/null | grep -q "cluster_slots_assigned:16384" &&
    redis-cli -h "$FIRST" -p 7001 cluster info 2>/dev/null | grep -q "cluster_state:ok"
}
if ready; then
  echo "cache cluster already formed"
  exit 0
fi
echo "forming cache cluster"
redis-cli --cluster create \
  glitch-redis-cache-1:7001 glitch-redis-cache-2:7002 glitch-redis-cache-3:7003 \
  glitch-redis-cache-4:7004 glitch-redis-cache-5:7005 glitch-redis-cache-6:7006 \
  --cluster-replicas 1 --cluster-yes
for i in $(seq 1 60); do
  if ready; then
    echo "cache cluster ready"
    exit 0
  fi
  sleep 1
done
echo "cache cluster did not become ready" >&2
exit 1
