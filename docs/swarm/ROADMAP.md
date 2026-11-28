# Synology CSI for Docker Swarm — roadmap v0.4

Status: proposed; no implementation or test results yet. NFSv4.1 only for the Swarm target. Synology owns storage, redundancy, snapshots and backup. Preserve upstream Kubernetes support and Apache-2.0 notices.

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

## Phase 2 — trusted control plane
Run a provisioner on Synology, with DSM credentials restricted to that service. Trusted deployment admission records stack ownership and immutable volume IDs; labels and volume names alone are not authorization. Controller verifies manager task assignment independently of workers. Default deny exports; authorize only assigned nodes with per-node mTLS control identity and evaluate WireGuard or other authenticated storage transport to prevent IP spoofing. Serialize export updates, reconcile after restart, enforce retain by default. No worker may grant itself access or delete snapshots. Use server-side fencing before granting a replacement single writer; verify live access revocation, not merely new mount denial.

## Phase 3 — node enforcement
Go systemd agent; mount namespace isolation, non-root workloads, capability restrictions, seccomp/AppArmor and firewall preventing direct container NFS access. Prototype BPF LSM cgroup/volume policy, default deny before workload starts; cover alternate mounts, file descriptors, mmap, async I/O and cgroup lifecycle. Verify ARM64 kernel support. Heartbeats and expiring server-side grants; test agent failure, false reports and control-plane partition. Investigate TPM/IMA/Keylime, but do not claim these prove live BPF enforcement. Full host root/kernel compromise can access active volumes and forge software-only reports; bound blast radius rather than promise host-proof storage.

## Phase 4 — broader Swarm platform (separate scope)
Evaluate userns-remap and gVisor compatibility and overhead. Caddy Docker Proxy, direct task discovery, host publishing or internal tunnel, no ingress routing mesh for proxy traffic; Cloudflare Tunnel only public entry. Benchmark overlay, macvlan/ipvlan; evaluate network policies and optional LAN VIP controller. Keep this separate from CSI compatibility.

## Release gates
Dedicated test Swarm, disposable DSM shares, baseline and repeatable p50/p95/p99 latency, throughput, CPU/RAM, NFS IOPS. Test cross-stack denial, unauthorized worker, spoofing, agent/controller failure, stale grants, partition, single-writer fencing, DSM reboot, snapshots and restore, rolling updates and rollback. Record versions, commands, raw results and explicit acceptance thresholds before production. No production deployment until reviewed and approved.

References: https://github.com/SynologyOpenSource/synology-csi ; https://github.com/olljanat/csi-plugins-for-docker-swarm ; https://github.com/container-storage-interface/spec ; https://docs.kernel.org/bpf/prog_lsm.html
