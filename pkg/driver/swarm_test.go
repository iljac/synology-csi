package driver

import (
	"context"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/SynologyOpenSource/synology-csi/pkg/dsm/webapi"
	"github.com/SynologyOpenSource/synology-csi/pkg/interfaces"
	"github.com/SynologyOpenSource/synology-csi/pkg/models"
	"github.com/SynologyOpenSource/synology-csi/pkg/utils"
	"github.com/container-storage-interface/spec/lib/go/csi"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"k8s.io/mount-utils"
)

func TestSwarmNodeDiscovery(t *testing.T) {
	t.Setenv("KUBERNETES_SERVICE_HOST", "")
	t.Setenv("KUBERNETES_SERVICE_PORT", "")
	ctx := context.Background()
	d, err := NewSwarmDriver("swarm-node-1", "unix:///tmp/csi.sock",
		"192.0.2.1, 192.0.2.2,192.0.2.1", nil, tools{})
	if err != nil {
		t.Fatal(err)
	}

	ns := NewNodeServer(d)
	got, err := ns.nodeAddresses(ctx)
	if err != nil || !reflect.DeepEqual(got, []string{"192.0.2.1", "192.0.2.2"}) {
		t.Fatalf("node addresses = %v, %v", got, err)
	}
	node, err := ns.NodeGetInfo(ctx, &csi.NodeGetInfoRequest{})
	if err != nil || node.GetNodeId() != "swarm-node-1" {
		t.Fatalf("NodeGetInfo = %v, %v", node, err)
	}
	caps, err := ns.NodeGetCapabilities(ctx, &csi.NodeGetCapabilitiesRequest{})
	if err != nil || len(caps.GetCapabilities()) != 1 ||
		caps.GetCapabilities()[0].GetRpc().GetType() != csi.NodeServiceCapability_RPC_STAGE_UNSTAGE_VOLUME {
		t.Fatalf("NodeGetCapabilities = %v, %v", caps, err)
	}

	for _, ips := range []string{"", "*", "192.0.2.0/24", "192.0.2.1,", "::1", "127.0.0.1", "224.0.0.1"} {
		if _, err := parseSwarmNodeIPs(ips); err == nil {
			t.Errorf("unexpectedly accepted %q", ips)
		}
	}
}

type swarmTestDSM struct {
	interfaces.IDsmService
	volume *models.K8sVolumeRespSpec
	create *models.CreateK8sVolumeSpec
}

func (d *swarmTestDSM) GetVolumeByName(name string) (*models.K8sVolumeRespSpec, error) {
	if d.volume != nil && models.GenShareName(name) == d.volume.Name {
		return d.volume, nil
	}
	return nil, nil
}

func (d *swarmTestDSM) GetVolume(id string) (*models.K8sVolumeRespSpec, error) {
	if d.volume != nil && d.volume.VolumeId == id {
		return d.volume, nil
	}
	return nil, nil
}

func (d *swarmTestDSM) CreateVolume(spec *models.CreateK8sVolumeSpec) (*models.K8sVolumeRespSpec, error) {
	d.create = spec
	d.volume = &models.K8sVolumeRespSpec{
		Name: spec.ShareName, VolumeId: "share-uuid", Protocol: spec.Protocol, SizeInBytes: spec.Size,
		DsmIp: "nas.example", Location: "/volume1", BaseDir: "/volume1/" + spec.ShareName,
		Source: "//nas.example/" + spec.ShareName,
		Share:  webapi.ShareInfo{Name: spec.ShareName, Desc: spec.ShareDescription},
	}
	return d.volume, nil
}

func (d *swarmTestDSM) DeleteVolume(id string) error {
	d.volume = nil
	return nil
}

func swarmMountCapability() *csi.VolumeCapability {
	return &csi.VolumeCapability{
		AccessType: &csi.VolumeCapability_Mount{Mount: &csi.VolumeCapability_MountVolume{}},
		AccessMode: &csi.VolumeCapability_AccessMode{Mode: csi.VolumeCapability_AccessMode_MULTI_NODE_MULTI_WRITER},
	}
}

func TestSwarmProvisioningUsesOnePersistentNFSShare(t *testing.T) {
	ctx := context.Background()
	dsm := &swarmTestDSM{}
	d, err := NewSwarmDriver("swarm-node-1", "unix:///tmp/csi.sock", "192.0.2.1", dsm, tools{})
	if err != nil {
		t.Fatal(err)
	}
	cs := NewControllerServer(d)
	caps, err := cs.ControllerGetCapabilities(ctx, &csi.ControllerGetCapabilitiesRequest{})
	if err != nil || len(caps.GetCapabilities()) != 1 ||
		caps.GetCapabilities()[0].GetRpc().GetType() != csi.ControllerServiceCapability_RPC_CREATE_DELETE_VOLUME {
		t.Fatalf("ControllerGetCapabilities = %v, %v", caps, err)
	}

	longPrefix := strings.Repeat("volume", 20)
	req := &csi.CreateVolumeRequest{
		Name: longPrefix + "one", VolumeCapabilities: []*csi.VolumeCapability{swarmMountCapability()},
		CapacityRange: &csi.CapacityRange{},
	}
	response, err := cs.CreateVolume(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	volume := response.GetVolume()
	if volume.GetVolumeContext()["protocol"] != utils.ProtocolNfs || volume.GetCapacityBytes() != utils.UNIT_GB {
		t.Fatalf("unexpected CSI volume %v", volume)
	}
	spec := dsm.create
	if spec == nil || spec.NfsVersion != "4.1" || spec.ShareDescription != models.SwarmNFSShareDescription ||
		len(spec.ShareName) > models.MaxShareLen || spec.ShareName == models.GenShareName(swarmVolumeName(longPrefix+"two")) {
		t.Fatalf("unexpected share spec %+v", spec)
	}
	dsm.create = nil
	retry, err := cs.CreateVolume(ctx, req)
	if err != nil || retry.GetVolume().GetVolumeId() != volume.GetVolumeId() || dsm.create != nil {
		t.Fatalf("pre-stage CreateVolume retry = %v, %v, create = %v", retry, err, dsm.create)
	}

	req.Parameters = map[string]string{"protocol": "iscsi"}
	if _, err := cs.CreateVolume(ctx, req); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("unexpected result for iSCSI request: %v", err)
	}
	req.Parameters = nil
	req.VolumeCapabilities[0].AccessType = &csi.VolumeCapability_Block{Block: &csi.VolumeCapability_BlockVolume{}}
	if _, err := cs.CreateVolume(ctx, req); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("unexpected result for block request: %v", err)
	}
	deleteReq := &csi.DeleteVolumeRequest{VolumeId: volume.GetVolumeId()}
	dsm.volume.Share.Desc = "unmanaged"
	if _, err := cs.DeleteVolume(ctx, deleteReq); status.Code(err) != codes.FailedPrecondition {
		t.Fatalf("unexpected result for unmarked volume deletion: %v", err)
	}
	dsm.volume.Share.Desc = models.SwarmNFSShareDescription
	for i := 0; i < 2; i++ {
		if _, err := cs.DeleteVolume(ctx, deleteReq); err != nil {
			t.Fatal(err)
		}
	}
	if dsm.volume != nil {
		t.Fatal("share was not deleted")
	}
}

func TestSwarmNFSNodePublishAndUnpublish(t *testing.T) {
	ctx := context.Background()
	d, err := NewSwarmDriver("swarm-node-1", "unix:///tmp/csi.sock", "192.0.2.1", nil, tools{})
	if err != nil {
		t.Fatal(err)
	}
	ns := NewNodeServer(d)
	mounter := mount.NewFakeMounter(nil)
	ns.Mounter.Interface = mounter
	target := filepath.Join(t.TempDir(), "published", "swarm-volume")
	staging := filepath.Join(t.TempDir(), "staged", "swarm-volume")
	req := &csi.NodePublishVolumeRequest{
		VolumeId: "share-uuid", TargetPath: target, StagingTargetPath: staging, Readonly: true,
		VolumeCapability: swarmMountCapability(),
		VolumeContext: map[string]string{
			"protocol": "nfs", "dsm": "nas.example", "baseDir": "/volume1/k8s-csi-sw-test",
		},
	}
	for i := 0; i < 2; i++ {
		if _, err := ns.NodePublishVolume(ctx, req); err != nil {
			t.Fatal(err)
		}
	}
	want := []mount.MountPoint{{Device: "nas.example:/volume1/k8s-csi-sw-test", Path: target,
		Type: "nfs", Opts: []string{"ro", "nfsvers=4.1"}}}
	if got, _ := mounter.List(); !reflect.DeepEqual(got, want) {
		t.Fatalf("mounts = %+v, want %+v", got, want)
	}
	for i := 0; i < 2; i++ {
		if _, err := ns.NodeUnpublishVolume(ctx, &csi.NodeUnpublishVolumeRequest{
			VolumeId: req.VolumeId, TargetPath: target,
		}); err != nil {
			t.Fatal(err)
		}
	}
	if got, _ := mounter.List(); len(got) != 0 {
		t.Fatalf("leftover mounts: %+v", got)
	}
	if _, err := ns.NodeUnstageVolume(ctx, &csi.NodeUnstageVolumeRequest{
		VolumeId: req.VolumeId, StagingTargetPath: staging,
	}); err != nil {
		t.Fatal(err)
	}
}
