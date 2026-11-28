package driver

import (
	"crypto/sha256"
	"fmt"
	"net/netip"
	"strings"

	"github.com/SynologyOpenSource/synology-csi/pkg/interfaces"
	"github.com/container-storage-interface/spec/lib/go/csi"
)

const swarmNFSVersion = "4.1"

// NewSwarmDriver uses the same NFS export clients on every plugin instance.
func NewSwarmDriver(nodeID, endpoint, nodeIPs string, dsmService interfaces.IDsmService, tools tools) (*Driver, error) {
	if strings.TrimSpace(nodeID) == "" || nodeID == "CSINode" {
		return nil, fmt.Errorf("Swarm requires an explicit per-node CSI node ID")
	}
	ips, err := parseSwarmNodeIPs(nodeIPs)
	if err != nil {
		return nil, err
	}

	d, err := NewControllerAndNodeDriver(nodeID, endpoint, dsmService, tools)
	if err != nil {
		return nil, err
	}
	d.swarmNodeIPs = ips
	d.csCap = nil
	d.addControllerServiceCapabilities([]csi.ControllerServiceCapability_RPC_Type{
		csi.ControllerServiceCapability_RPC_CREATE_DELETE_VOLUME,
	})
	d.nsCap = nil
	d.addNodeServiceCapabilities([]csi.NodeServiceCapability_RPC_Type{
		csi.NodeServiceCapability_RPC_STAGE_UNSTAGE_VOLUME,
	})
	return d, nil
}

func parseSwarmNodeIPs(value string) ([]string, error) {
	var addresses []string
	seen := make(map[netip.Addr]bool)
	for _, raw := range strings.Split(value, ",") {
		ip, err := netip.ParseAddr(strings.TrimSpace(raw))
		if err != nil || !ip.Is4() || !ip.IsGlobalUnicast() || ip.IsLoopback() {
			return nil, fmt.Errorf("Swarm NFS clients must be a comma-separated list of unicast IPv4 addresses")
		}
		if !seen[ip] {
			addresses = append(addresses, ip.String())
			seen[ip] = true
		}
	}
	return addresses, nil
}

// DSM limits share names to 32 bytes. Hash the full Docker name to avoid
// collisions caused by truncating long names with a common prefix.
func swarmVolumeName(name string) string {
	hash := sha256.Sum256([]byte(name))
	return fmt.Sprintf("sw-%x", hash[:10])
}
