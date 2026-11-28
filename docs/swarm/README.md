# Synology CSI for Docker Swarm

This compatibility preview provisions one DSM Shared Folder per Docker Cluster
Volume and mounts it over NFSv4.1. Use an isolated test Swarm and disposable
shares. See the [roadmap](ROADMAP.md) for the verification record.

## Prepare the lab

- Use Linux AMD64 or ARM64 hosts with rootful Docker Engine and the NFSv4.1 kernel
  client. Cluster Volumes require a Swarm manager and Engine API 1.42 or newer.
  Use the same Engine release across the lab and record its version.
- Use one dedicated DSM with NFSv4.1 enabled, a Btrfs volume for Shared Folders,
  and verified HTTPS for the DSM API. Confirm API access and TCP 2049 reachability
  from each eligible host. Use the IPv4 source addresses that DSM actually sees,
  especially on hosts with separate control and storage networks.
- On every manager and eligible worker, create a root-owned, mode-0600
  `/etc/synology/client-info.yml` outside the checkout. Follow the
  [client-info template](../../config/client-info-template.yml) with exactly one
  `clients` entry, `https: true`, and the correct HTTPS port. Supply `tlsCACert`
  for a private CA and leave certificate verification enabled. All instances
  should point at the same DSM. The plugin mounts the file read-only.

## Build and install

Build both bundles from the repository root with Docker Buildx. The output paths
must be new directories. A single Linux builder can build both targets.

```sh
mkdir -p bin
./deploy/swarm/build.sh amd64 bin/synology-swarm-amd64
./deploy/swarm/build.sh arm64 bin/synology-swarm-arm64
```

If your build network uses a private CA, set `SWARM_BUILD_CA` to an augmented
local CA bundle for dependency downloads. BuildKit mounts it temporarily.

Copy the matching bundle to each manager and eligible worker. Keep the plugin
name identical on every host. Set `SWARM_NODE_IPS` to the same comma-separated
list everywhere, using the actual NFS client IPv4 addresses in place of the
examples. Run these commands on each node using its local daemon.

```sh
plugin=synology-csi:swarm
bundle=bin/synology-swarm-amd64  # Use the arm64 bundle on ARM64.
node_id=$(docker info --format '{{.Swarm.NodeID}}')
test -n "$node_id" || exit 1

docker plugin create "$plugin" "$bundle"
docker plugin set "$plugin" \
  CSI_NODE_ID="$node_id" \
  SWARM_NODE_IPS=192.0.2.10,192.0.2.11
docker plugin enable "$plugin"
docker plugin inspect --format '{{.Enabled}} {{json .Config.Interface}}' "$plugin"
```

For a different host-side credential file path, set
`client-info.source=/absolute/path/client-info.yml` with `docker plugin set`
while the plugin is disabled. Keep the file contents on the host.

## Provision a volume and attach it to a service

Run on a manager. Use a unique name for each test volume. Docker uses the
cluster-specific flags to select CSI provisioning.

```sh
docker volume create \
  --driver synology-csi:swarm --type mount --scope multi --sharing all \
  --required-bytes 1G --opt location=/volume1 synology-csi-smoke

docker volume ls --cluster
docker volume inspect synology-csi-smoke
```

Wait for the cluster volume to show as created. In DSM, confirm exactly one
Shared Folder with a `k8s-csi-sw-` prefix and a 1 GiB quota on the selected Btrfs
volume. The name is derived from the Docker volume name, so retries reuse the
same share. Keep the share's description intact. The driver uses it to identify
the NFS share before the first mount.

Create a one-replica service that writes a marker once and logs it on every run.

```sh
docker service create --name synology-csi-smoke \
  --mount type=cluster,src=synology-csi-smoke,dst=/data \
  alpine:3.23 sh -ec '
    if [ ! -f /data/marker ]; then hostname > /data/marker; fi
    cat /data/marker
    sleep infinity
  '

docker service ps --no-trunc synology-csi-smoke
docker service logs synology-csi-smoke
```

In DSM, verify that the export has the configured NFS client addresses. A
running task should log the marker and the cluster volume should show in use.
If the task cannot write, verify the Shared Folder's NFS root mapping and
permissions for the task's UID/GID.

## Integration checks and cleanup

1. On the manager, force a service update and verify that the new task logs the
   original marker. Drain its test node to force placement onto a second eligible
   node, then verify the marker again. Restore the test node to active afterward.
2. Add a second service with
   `--mount type=cluster,src=synology-csi-smoke,dst=/data,readonly`. Verify it can
   read the marker and that `touch /data/must-fail` fails inside the task.
   For multi-writer testing, schedule two write-enabled services on different
   eligible nodes and have each write a distinct file and read the other's file.
3. Remove the test services and wait for the volume to stop showing in use.
   Check that it can be attached again and its marker persists. For a plugin
   restart test, disable and re-enable the plugin on an idle test node before
   attaching again. Keeping the cluster volume preserves the share.
4. For the disposable volume only, run `docker volume rm synology-csi-smoke`
   and confirm that Docker removes the cluster volume and DSM removes the share.
   Volume removal requests backend deletion. Use normal removal so you can
   verify the delete RPC. Once no test volumes depend on it, disable and remove
   the plugin on each node.

Run the automated tests with `go test ./pkg/...`. The repository's existing
`test/sanity` suite requires a configured DSM, secrets file, and Kubernetes
environment.

## MVP limits

- DSM credentials are present on every plugin host. Workers configure the same
  read-write export list during staging and can retry export creation. Unstaging
  leaves those rules in place. When retiring a node, update the configuration on
  every host and remove its old grant in DSM. Swarm placement is separate from
  export access and provides no storage fencing or per-service authorization.
- Keep one Swarm and one plugin alias per dedicated DSM for this preview. Share
  names are stable by Docker volume name within that DSM. Native Cluster Volume
  provisioning supports mount volumes with Swarm single-node writer or
  multi-node multi-writer access. A task can request a read-only mount. Dedicated
  read-only volume modes, snapshots, clones, resizing, and a separate retain
  policy are outside the Swarm MVP.
- Use `docker service create` for the documented path. Stack configuration
  parsing accepts `type: cluster` on the reviewed CLI, but stack deployment
  with a live Cluster Volume remains unverified.
- Live Synology provisioning, kernel NFS mounting and propagation, workload
  restarts, multi-node rescheduling, read-only and multi-writer service behavior,
  and DSM deletion require the lab checks above.

Docker's managed interfaces and Cluster Volume lifecycle are described in the
[Moby Cluster Volumes guide](https://github.com/moby/moby/blob/master/docs/cluster_volumes.md).
