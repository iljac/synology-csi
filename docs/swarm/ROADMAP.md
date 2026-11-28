# Synology CSI for Docker Swarm — roadmap v0.4

Status: Phase 1 implementation is available for lab validation. NFSv4.1 only for the Swarm target. Synology owns storage, redundancy, snapshots and backup. Preserve upstream Kubernetes support and Apache-2.0 notices.

## Immediate priority and scope
Port the existing working Synology CSI implementation to Docker Swarm first, with minimal changes and one DSM Shared Folder per Docker volume. Preserve existing provisioning and NFS behavior for isolated test use. Do not implement subdirectory exports, a new provisioner, BPF LSM or hardware attestation during the compatibility MVP. Subdirectory exports are deferred research; existing DSM-managed Shared Folders remain the baseline. Phase 2 follows only after compatibility is demonstrated. Phase 3 and broader platform work are deferred. The compatibility MVP is not approved for production.

## Initial source review
- main.go starts a combined controller/node driver.
- pkg/driver/nodeserver.go imports Kubernetes client-go; getNodeAddress, nodeStageNFSVolume and the NodePublishVolume retry path need review. Workers must not be allowed to modify export privileges in the hardened design.
- pkg/dsm/service/share_volume.go implements share provisioning and discovery; discovery currently uses export rules to distinguish NFS from SMB, so zero-grant volumes need explicit durable protocol metadata.
- pkg/dsm/webapi/share.go provides ShareCreate, ShareNfsPrivilegeSave/Load, quota and snapshot operations. Existing readback checks are not proof of effective revocation; test exact rule removal and live file handles.
- pkg/driver/controllerserver.go implements CSI lifecycle RPCs. Verify capabilities and attach semantics against the selected Docker Engine version.

## Phase 1 — compatibility
Pin upstream revision and Docker/DSM versions. Review CSI Swarm reference implementations, managed plugin packaging, socket paths and mount propagation. Replace Kubernetes node discovery with an explicit Swarm-compatible provider. Build amd64/arm64. Test create, publish, unpublish, delete/retain, restart, reschedule, read-only and multi-writer semantics. Verify cluster-volume creation and stack deployment; if unsupported use a trusted deployment wrapper or legacy Volume Plugin adapter. Use isolated disposable shares only.

### Implementation and verification

Base revision `1ed746a732004b7679804a07a2a1efa5fd3a13a8` contains the
combined controller and node server. Kubernetes manifests and the existing
DSM APIs for Shared Folder creation, quota, export privileges and deletion
carry through the Swarm implementation.

| Area | Result |
| --- | --- |
| Kubernetes coupling | The default driver still discovers InternalIP addresses with the in-cluster Kubernetes client. Swarm mode takes a stable per-node ID and an explicit list of NFS client IPv4 addresses. Its workers need neither Kubernetes access nor a Docker socket. |
| CSI lifecycle | SwarmKit skips controller attach when the driver omits `PUBLISH_UNPUBLISH_VOLUME`. Staging configures the export through the existing DSM path. Publishing mounts NFSv4.1 at SwarmKit’s target. Unstaging requires no mount cleanup because the only mount is at the publish target. |
| DSM identity | The full Docker name is hashed to fit the DSM name limit. The share description marks the protocol before any node grants access, so create retries recover the share and delete can verify ownership. The MVP uses one DSM per Swarm and one plugin alias on that DSM. |
| Packaging | A combined managed plugin exposes both Docker CSI interfaces over a Unix socket. The root filesystem includes the NFS helper and declares `/data/published` for mount propagation. BuildKit builds AMD64 and ARM64 without executing target binaries. |
| Baseline | With Go 1.21.13, every unit package passed at the base revision. The existing DSM-dependent `test/sanity` suite stopped at setup because no client configuration was present. |
| Updated tests | `go test -count=1 -p 4 ./pkg/...` and `go build ./...` passed with Go 1.21.13. New tests cover node settings, controller capabilities, pre-stage retry, deletion ownership, and publish/unpublish against a fake mounter. |
| Build and runtime smoke checks | Docker 29.9.2 with Buildx 0.31.0 built both plugin bundles. The driver and NFS helper were checked for matching ELF architectures. The daemon accepted AMD64 plugin creation and configuration. A local TLS DSM stub and the packaged AMD64 binary passed CSI identity, probe, and controller/node discovery over the Unix socket. |
| Lab validation pending | The available daemon is rootless with Swarm inactive. Its OCI runtime rejected plugin enablement because the kernel lacks time namespaces. No live DSM was available. Actual Cluster Volume creation, mount propagation, restarts, rescheduling, multi-writer and read-only workloads, retention, deletion, and stack deployment still need the lab procedures. The reviewed Docker CLI accepted stack configuration parsing for `type: cluster`. |

The managed-plugin layout follows Moby’s Cluster Volumes guide. The
Hetzner CSI Swarm integration provides an example of a combined plugin with
consistent names across managers and workers. SwarmKit’s controller and node
clients define the specific RPCs and paths used for the decisions above.
[Moby Cluster Volumes](https://github.com/moby/moby/blob/master/docs/cluster_volumes.md) ·
[Hetzner Swarm installation](https://github.com/hetznercloud/csi-driver/blob/main/docs/docker-swarm/README.md) ·
[SwarmKit controller](https://github.com/moby/swarmkit/blob/master/manager/csi/plugin.go) ·
[SwarmKit node](https://github.com/moby/swarmkit/blob/master/agent/csi/plugin/plugin.go)

See the [Swarm installation and integration guide](README.md) for the lab
procedure. Phase 2 remains gated on live compatibility testing.

## Phase 2 — trusted control plane
Run a provisioner on Synology, with DSM credentials restricted to that service. Trusted deployment admission records stack ownership and immutable volume IDs; labels and volume names alone are not authorization. Controller verifies manager task assignment independently of workers. Default deny exports; authorize only assigned nodes with per-node mTLS control identity and evaluate WireGuard or other authenticated storage transport to prevent IP spoofing. Serialize export updates, reconcile after restart, enforce retain by default. No worker may grant itself access or delete snapshots. Use server-side fencing before granting a replacement single writer; verify live access revocation, not merely new mount denial.

## Phase 3 — node enforcement
Go systemd agent; mount namespace isolation, non-root workloads, capability restrictions, seccomp/AppArmor and firewall preventing direct container NFS access. Prototype BPF LSM cgroup/volume policy, default deny before workload starts; cover alternate mounts, file descriptors, mmap, async I/O and cgroup lifecycle. Verify ARM64 kernel support. Heartbeats and expiring server-side grants; test agent failure, false reports and control-plane partition. Investigate TPM/IMA/Keylime, but do not claim these prove live BPF enforcement. Full host root/kernel compromise can access active volumes and forge software-only reports; bound blast radius rather than promise host-proof storage.

## Phase 4 — broader Swarm platform (separate scope)
Evaluate userns-remap and gVisor compatibility and overhead. Caddy Docker Proxy, direct task discovery, host publishing or internal tunnel, no ingress routing mesh for proxy traffic; Cloudflare Tunnel only public entry. Benchmark overlay, macvlan/ipvlan; evaluate network policies and optional LAN VIP controller. Keep this separate from CSI compatibility.

## Release gates
Dedicated test Swarm, disposable DSM shares, baseline and repeatable p50/p95/p99 latency, throughput, CPU/RAM, NFS IOPS. Test cross-stack denial, unauthorized worker, spoofing, agent/controller failure, stale grants, partition, single-writer fencing, DSM reboot, snapshots and restore, rolling updates and rollback. Record versions, commands, raw results and explicit acceptance thresholds before production. No production deployment until reviewed and approved.

References: https://github.com/SynologyOpenSource/synology-csi ; https://github.com/olljanat/csi-plugins-for-docker-swarm ; https://github.com/container-storage-interface/spec ; https://docs.kernel.org/bpf/prog_lsm.html
