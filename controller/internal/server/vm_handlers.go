package server

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/Two-Skoopz-Studio/twoskoopz-cloud/controller/internal/database"
	"github.com/Two-Skoopz-Studio/twoskoopz-cloud/controller/internal/kubevirt"
	"github.com/Two-Skoopz-Studio/twoskoopz-cloud/controller/internal/template"
	pb "github.com/Two-Skoopz-Studio/twoskoopz-cloud/proto/generated/go/vmmanager"
)

// ======================================================================
// CreateVM
// ======================================================================

func (s *VMManagerServer) CreateVM(ctx context.Context, req *pb.CreateVMRequest) (*pb.CreateVMResponse, error) {
	// --- validate -------------------------------------------------------
	if err := validateName(req.GetName()); err != nil {
		return nil, err
	}
	ns := sanitizeNamespace(req.GetNamespace())
	cpu := req.GetCpuCores()
	if cpu < minCPU || cpu > maxCPU {
		return nil, status.Errorf(codes.InvalidArgument,
			"cpu_cores must be between %d and %d, got %d", minCPU, maxCPU, cpu)
	}
	mem := req.GetMemoryMib()
	if mem < minMemoryMiB || mem > maxMemoryMiB {
		return nil, status.Errorf(codes.InvalidArgument,
			"memory_mib must be between %d and %d, got %d", minMemoryMiB, maxMemoryMiB, mem)
	}
	imageURL := strings.TrimSpace(req.GetCloudInitImageUrl())
	if imageURL == "" {
		return nil, status.Error(codes.InvalidArgument, "cloud_init_image_url is required")
	}

	// --- resolve image reference ------------------------------------------
	// If the user passes a bare name (no ://), treat it as a reference to an
	// existing DataVolume. Otherwise treat it as a URL for a new import.
	var imageName string
	if isImageName(imageURL) {
		// Bare name — resolve to an existing DataVolume.
		imageName = imageURL
		dv, err := s.kvClient.GetDataVolume(ctx, imageName, ns)
		if err != nil {
			return nil, status.Errorf(codes.Internal, "lookup DataVolume %s/%s: %v", ns, imageName, err)
		}
		if dv == nil {
			return nil, status.Errorf(codes.NotFound,
				"DataVolume %s/%s does not exist — create an image first", ns, imageName)
		}
		// Now look up the DV image URL from the database for inventory tracking.
		dbImg, err := s.queries.GetImage(ctx, &database.GetImageParams{
			Name: imageName, Namespace: ns,
		})
		if err == nil {
			imageURL = dbImg.ImageUrl
		}
	} else {
		// Full URL — derive a DataVolume name from the URL and ensure it exists.
		imageName = deriveImageName(req.GetName(), imageURL)
		dvExists, err := s.kvClient.DataVolumeExists(ctx, imageName, ns)
		if err != nil {
			return nil, status.Errorf(codes.Internal, "check base DataVolume: %v", err)
		}
		if !dvExists {
			dvYAML, err := s.tmpl.RenderDataVolume(template.DataVolumeTemplateData{
				ImageName:   imageName,
				Namespace:   ns,
				ImageURL:    imageURL,
				StorageSize: defaultStorageSize,
			})
			if err != nil {
				return nil, status.Errorf(codes.Internal, "render DataVolume template: %v", err)
			}
			if _, _, err := s.kvClient.ApplyDataVolume(ctx, dvYAML); err != nil {
				return nil, status.Errorf(codes.Internal, "apply base DataVolume: %v", err)
			}
		}
	}

	// --- render and apply VirtualMachine --------------------------------
	vmYAML, err := s.tmpl.RenderVirtualMachine(template.VMTemplateData{
		Name:                 req.GetName(),
		Namespace:            ns,
		CPU:                  cpu,
		MemoryMiB:            mem,
		ImageName:            imageName,
		StorageSize:          defaultStorageSize,
		Username:             req.GetUsername(),
		SSHKey:               req.GetSshKey(),
		CloudInitUserData:    renderCloudInitUserData(req.GetName(), req.GetIpAddress(), req.GetUsername(), req.GetSshKey()),
		Running:              true,
		CloudInitNetworkData: s.renderCloudInitNetworkData(req.GetName(), req.GetIpAddress()),
	})
	if err != nil {
		return nil, status.Errorf(codes.Internal, "render VM template: %v", err)
	}
	if _, _, err := s.kvClient.ApplyVirtualMachine(ctx, vmYAML); err != nil {
		return nil, status.Errorf(codes.Internal, "apply VirtualMachine: %v", err)
	}

	// --- persist ---------------------------------------------------------
	ip := sanitizeIP(req.GetIpAddress())
	statusPending := pb.VMState_VM_STATE_PENDING.String()
	if err := s.queries.InsertVM(ctx, &database.InsertVMParams{
		Name:      req.GetName(),
		Namespace: ns,
		CpuCores:  cpu,
		MemoryMib: mem,
		IpAddress: ip,
		ImageUrl:  imageURL,
		Status:    statusPending,
	}); err != nil {
		return nil, status.Errorf(codes.Internal, "persist inventory: %v", err)
	}

	// Look up the newly created VM to get its UUID.
	created, _ := s.queries.GetVM(ctx, &database.GetVMParams{
		Name: req.GetName(), Namespace: ns,
	})

	return &pb.CreateVMResponse{
		Vm: &pb.VirtualMachine{
			Id:                vmIDString(created),
			Name:              req.GetName(),
			Namespace:         ns,
			CpuCores:          cpu,
			MemoryMib:         mem,
			IpAddress:         ip,
			CloudInitImageUrl: imageURL,
			State:             pb.VMState_VM_STATE_PENDING,
		},
	}, nil
}

// ======================================================================
// GetVM
// ======================================================================

func (s *VMManagerServer) GetVM(ctx context.Context, req *pb.GetVMRequest) (*pb.GetVMResponse, error) {
	// Resolve by ID if provided; otherwise use name+namespace.
	name, ns, err := s.resolveVM(ctx, req.GetId(), req.GetName(), req.GetNamespace())
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, status.Errorf(codes.NotFound,
				"vm with id %s not found", req.GetId())
		}
		return nil, status.Errorf(codes.Internal, "resolve vm: %v", err)
	}

	// Try to fetch live status from KubeVirt.
	vm, err := s.kvClient.GetVM(ctx, name, ns)
	if err != nil {
		// Fall back to database if cluster lookup fails.
		rec, dbErr := s.queries.GetVM(ctx, &database.GetVMParams{
			Name: name, Namespace: ns,
		})
		if dbErr != nil {
			return nil, status.Errorf(codes.NotFound,
				"vm %s/%s not found in cluster or inventory", ns, name)
		}
		return &pb.GetVMResponse{Vm: vmToProto(rec)}, nil
	}

	_, printableStatus := kubevirt.VMRunningStatus(vm)
	ip := kubevirt.GetVMIPAddress(ctx, s.kvClient, vm)

	// Look up the DB record for CPU, memory, image URL, and ID — these are the
	// authoritative values set during CreateVM / UpdateVM.
	var cpu int32 = 1
	var mem int64 = 512
	var imageURL, vmID string
	if rec, dbErr := s.queries.GetVM(ctx, &database.GetVMParams{
		Name: name, Namespace: ns,
	}); dbErr == nil {
		cpu = rec.CpuCores
		mem = rec.MemoryMib
		imageURL = rec.ImageUrl
		vmID = rec.ID.String()
	} else {
		// Fall back to extracting from the KubeVirt VM object.
		if c := kubevirt.VMCPU(vm); c != 0 {
			cpu = c
		}
		if m := kubevirt.VMMemoryMiB(vm); m != 0 {
			mem = m
		}
	}

	// Update the database asynchronously so inventory stays fresh.
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := s.queries.UpdateVMStatus(ctx, &database.UpdateVMStatusParams{
			Name:      name,
			Namespace: ns,
			Status:    printableStatus,
			IpAddress: ip,
		}); err != nil {
			slog.Warn("failed to update VM status in inventory", "name", name, "namespace", ns, "error", err)
		}
	}()

	return &pb.GetVMResponse{
		Vm: &pb.VirtualMachine{
			Id:                vmID,
			Name:              name,
			Namespace:         ns,
			CpuCores:          cpu,
			MemoryMib:         mem,
			IpAddress:         ip,
			CloudInitImageUrl: imageURL,
			State:             parseVMState(printableStatus),
		},
	}, nil
}

// ======================================================================
// UpdateVM
// ======================================================================

func (s *VMManagerServer) UpdateVM(ctx context.Context, req *pb.UpdateVMRequest) (*pb.UpdateVMResponse, error) {
	// Resolve by ID if provided; otherwise use name+namespace.
	name, ns, err := s.resolveVM(ctx, req.GetId(), req.GetName(), req.GetNamespace())
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, status.Errorf(codes.NotFound,
				"vm with id %s not found", req.GetId())
		}
		return nil, status.Errorf(codes.Internal, "resolve vm: %v", err)
	}

	// Validate fields that are being updated.
	if cpu := req.GetCpuCores(); cpu != 0 && (cpu < minCPU || cpu > maxCPU) {
		return nil, status.Errorf(codes.InvalidArgument,
			"cpu_cores must be between %d and %d, got %d", minCPU, maxCPU, cpu)
	}
	if mem := req.GetMemoryMib(); mem != 0 && (mem < minMemoryMiB || mem > maxMemoryMiB) {
		return nil, status.Errorf(codes.InvalidArgument,
			"memory_mib must be between %d and %d, got %d", minMemoryMiB, maxMemoryMiB, mem)
	}

	// Load existing record.
	existing, err := s.queries.GetVM(ctx, &database.GetVMParams{
		Name: name, Namespace: ns,
	})
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, status.Errorf(codes.NotFound,
				"vm %s/%s not found in inventory", ns, req.GetName())
		}
		return nil, status.Errorf(codes.Internal, "lookup vm: %v", err)
	}

	// Merge request fields over existing values.
	imageURL := existing.ImageUrl
	if u := strings.TrimSpace(req.GetCloudInitImageUrl()); u != "" {
		imageURL = u
	}
	cpu := existing.CpuCores
	if c := req.GetCpuCores(); c != 0 {
		cpu = c
	}
	mem := existing.MemoryMib
	if m := req.GetMemoryMib(); m != 0 {
		mem = m
	}
	ip := existing.IpAddress
	if reqIp := sanitizeIP(req.GetIpAddress()); reqIp != "" {
		ip = reqIp
	}

	// Re-render and apply to cluster.
	imageName := deriveImageName(name, imageURL)
	vmYAML, err := s.tmpl.RenderVirtualMachine(template.VMTemplateData{
		Name:                 name,
		Namespace:            ns,
		CPU:                  cpu,
		MemoryMiB:            mem,
		ImageName:            imageName,
		StorageSize:          defaultStorageSize,
		Username:             req.GetUsername(),
		SSHKey:               req.GetSshKey(),
		CloudInitUserData:    renderCloudInitUserData(name, ip, req.GetUsername(), req.GetSshKey()),
		Running:              true,
		CloudInitNetworkData: s.renderCloudInitNetworkData(name, ip),
	})
	if err != nil {
		return nil, status.Errorf(codes.Internal, "render VM template: %v", err)
	}
	if _, _, err := s.kvClient.ApplyVirtualMachine(ctx, vmYAML); err != nil {
		return nil, status.Errorf(codes.Internal, "apply VirtualMachine update: %v", err)
	}

	// Persist.
	if err := s.queries.UpdateVM(ctx, &database.UpdateVMParams{
		Name:      name,
		Namespace: ns,
		CpuCores:  cpu,
		MemoryMib: mem,
		ImageUrl:  imageURL,
	}); err != nil {
		return nil, status.Errorf(codes.Internal, "update inventory: %v", err)
	}

	return &pb.UpdateVMResponse{
		Vm: &pb.VirtualMachine{
			Id:                existing.ID.String(),
			Name:              name,
			Namespace:         ns,
			CpuCores:          cpu,
			MemoryMib:         mem,
			IpAddress:         ip,
			CloudInitImageUrl: imageURL,
		},
	}, nil
}

// ======================================================================
// StartVM
// ======================================================================

func (s *VMManagerServer) StartVM(ctx context.Context, req *pb.VMNameRequest) (*pb.VMStateResponse, error) {
	name, ns, err := s.resolveVM(ctx, req.GetId(), req.GetName(), req.GetNamespace())
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, status.Errorf(codes.NotFound,
				"vm with id %s not found", req.GetId())
		}
		return nil, status.Errorf(codes.Internal, "resolve vm: %v", err)
	}

	if err := s.kvClient.StartVM(ctx, name, ns); err != nil {
		return nil, status.Errorf(codes.Internal, "start vm %s/%s: %v", ns, name, err)
	}

	if err := s.queries.UpdateVMStatus(ctx, &database.UpdateVMStatusParams{
		Name:      name,
		Namespace: ns,
		Status:    pb.VMState_VM_STATE_STARTING.String(),
	}); err != nil {
		slog.Warn("failed to update VM status in inventory", "name", name, "namespace", ns, "error", err)
	}

	return &pb.VMStateResponse{
		Vm: &pb.VirtualMachine{
			Name:      name,
			Namespace: ns,
			State:     pb.VMState_VM_STATE_STARTING,
		},
	}, nil
}

// ======================================================================
// StopVM
// ======================================================================

func (s *VMManagerServer) StopVM(ctx context.Context, req *pb.VMNameRequest) (*pb.VMStateResponse, error) {
	name, ns, err := s.resolveVM(ctx, req.GetId(), req.GetName(), req.GetNamespace())
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, status.Errorf(codes.NotFound,
				"vm with id %s not found", req.GetId())
		}
		return nil, status.Errorf(codes.Internal, "resolve vm: %v", err)
	}

	if err := s.kvClient.StopVM(ctx, name, ns); err != nil {
		return nil, status.Errorf(codes.Internal, "stop vm %s/%s: %v", ns, name, err)
	}

	if err := s.queries.UpdateVMStatus(ctx, &database.UpdateVMStatusParams{
		Name:      name,
		Namespace: ns,
		Status:    pb.VMState_VM_STATE_STOPPING.String(),
	}); err != nil {
		slog.Warn("failed to update VM status in inventory", "name", name, "namespace", ns, "error", err)
	}

	return &pb.VMStateResponse{
		Vm: &pb.VirtualMachine{
			Name:      name,
			Namespace: ns,
			State:     pb.VMState_VM_STATE_STOPPING,
		},
	}, nil
}

// ======================================================================
// RestartVM
// ======================================================================

func (s *VMManagerServer) RestartVM(ctx context.Context, req *pb.VMNameRequest) (*pb.VMStateResponse, error) {
	name, ns, err := s.resolveVM(ctx, req.GetId(), req.GetName(), req.GetNamespace())
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, status.Errorf(codes.NotFound,
				"vm with id %s not found", req.GetId())
		}
		return nil, status.Errorf(codes.Internal, "resolve vm: %v", err)
	}

	if err := s.kvClient.RestartVM(ctx, name, ns); err != nil {
		return nil, status.Errorf(codes.Internal, "restart vm %s/%s: %v", ns, name, err)
	}

	if err := s.queries.UpdateVMStatus(ctx, &database.UpdateVMStatusParams{
		Name:      name,
		Namespace: ns,
		Status:    pb.VMState_VM_STATE_RESTARTING.String(),
	}); err != nil {
		slog.Warn("failed to update VM status in inventory", "name", name, "namespace", ns, "error", err)
	}

	return &pb.VMStateResponse{
		Vm: &pb.VirtualMachine{
			Name:      name,
			Namespace: ns,
			State:     pb.VMState_VM_STATE_RESTARTING,
		},
	}, nil
}

// ======================================================================
// DeleteVM
// ======================================================================

func (s *VMManagerServer) DeleteVM(ctx context.Context, req *pb.VMNameRequest) (*pb.DeleteVMResponse, error) {
	name, ns, err := s.resolveVM(ctx, req.GetId(), req.GetName(), req.GetNamespace())
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, status.Errorf(codes.NotFound,
				"vm with id %s not found", req.GetId())
		}
		return nil, status.Errorf(codes.Internal, "resolve vm: %v", err)
	}

	// Mark deleting so inventory reflects intent.
	if err := s.queries.UpdateVMStatus(ctx, &database.UpdateVMStatusParams{
		Name:      name,
		Namespace: ns,
		Status:    pb.VMState_VM_STATE_DELETING.String(),
	}); err != nil {
		slog.Warn("failed to update VM status in inventory", "name", name, "namespace", ns, "error", err)
	}

	if err := s.kvClient.DeleteVM(ctx, name, ns); err != nil {
		if !strings.Contains(err.Error(), "not found") {
			return nil, status.Errorf(codes.Internal, "delete vm %s/%s: %v", ns, name, err)
		}
	}

	if err := s.queries.DeleteVM(ctx, &database.DeleteVMParams{
		Name: name, Namespace: ns,
	}); err != nil {
		return &pb.DeleteVMResponse{
			Success: true,
			Message: fmt.Sprintf("VM deleted from cluster but inventory cleanup failed: %v", err),
		}, nil
	}

	return &pb.DeleteVMResponse{
		Success: true,
		Message: fmt.Sprintf("VM %s/%s deleted", ns, name),
	}, nil
}
