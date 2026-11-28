#!/bin/sh
set -eu

exec /usr/local/bin/synology-csi-driver \
    --swarm \
    --endpoint "${CSI_ENDPOINT:?CSI endpoint is required}" \
    --nodeid "${CSI_NODE_ID:?CSI node ID is required}" \
    --swarm-node-ips "${SWARM_NODE_IPS:?Swarm node IPs are required}" \
    --client-info /etc/synology/client-info.yml
