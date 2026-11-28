#!/bin/sh
set -eu

if [ "$#" -ne 2 ]; then
    echo "Usage: $0 {amd64|arm64} OUTPUT_DIRECTORY" >&2
    exit 2
fi

arch=$1
case "$arch" in
    amd64|arm64) ;;
    *) echo "Unsupported architecture: $arch" >&2; exit 2 ;;
esac

# Build into a fresh directory to keep stale files out of the plugin rootfs.
output=$2
mkdir "$output"
repo=$(CDPATH= cd "$(dirname "$0")/../.." && pwd)
set --
if [ -n "${SWARM_BUILD_CA:-}" ]; then
    set -- --secret "id=swarm_build_ca,src=$SWARM_BUILD_CA"
fi
docker buildx build "$@" --platform "linux/$arch" \
    --file "$repo/deploy/swarm/Dockerfile" \
    --output "type=local,dest=$output/rootfs" "$repo"
cp "$repo/deploy/swarm/config.json" "$output/config.json"
