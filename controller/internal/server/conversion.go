package server

import (
	"strings"

	pb "github.com/Two-Skoopz-Studio/twoskoopz-cloud/proto/generated/go/vmmanager"

	"github.com/Two-Skoopz-Studio/twoskoopz-cloud/controller/internal/database"
)

// parseVMState converts a KubeVirt printableStatus string to a VMState enum.
func parseVMState(s string) pb.VMState {
	switch strings.ToLower(s) {
	case "running":
		return pb.VMState_VM_STATE_RUNNING
	case "stopped":
		return pb.VMState_VM_STATE_STOPPED
	case "stopping":
		return pb.VMState_VM_STATE_STOPPING
	case "starting":
		return pb.VMState_VM_STATE_STARTING
	case "provisioning", "pending":
		return pb.VMState_VM_STATE_PENDING
	case "error", "failed":
		return pb.VMState_VM_STATE_ERROR
	case "terminating", "deleting":
		return pb.VMState_VM_STATE_DELETING
	default:
		return pb.VMState_VM_STATE_UNSPECIFIED
	}
}

// vmToProto converts a database Vm row to a protobuf VirtualMachine.
func vmToProto(v *database.Vm) *pb.VirtualMachine {
	return &pb.VirtualMachine{
		Id:                v.ID.String(),
		Name:              v.Name,
		Namespace:         v.Namespace,
		CpuCores:          v.CpuCores,
		MemoryMib:         v.MemoryMib,
		IpAddress:         v.IpAddress,
		CloudInitImageUrl: v.ImageUrl,
		State:             parseVMState(v.Status),
	}
}
