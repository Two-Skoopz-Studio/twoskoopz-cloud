// Package server implements the VMManager gRPC service. It orchestrates
// KubeVirt operations and persists inventory state to PostgreSQL via SQLC-
// generated queries.
package server

import (
	"context"
	"database/sql"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/Two-Skoopz-Studio/twoskoopz-cloud/controller/internal/database"
	"github.com/Two-Skoopz-Studio/twoskoopz-cloud/controller/internal/kubevirt"
	"github.com/Two-Skoopz-Studio/twoskoopz-cloud/controller/internal/template"
	pb "github.com/Two-Skoopz-Studio/twoskoopz-cloud/proto/generated/go/vmmanager"
)

// ---------------------------------------------------------------------------
// Validation constants
// ---------------------------------------------------------------------------

const (
	defaultNamespace  = "default"
	defaultStorageSize = "10Gi"
	minCPU            = 1
	maxCPU            = 64
	minMemoryMiB      = 512
	maxMemoryMiB      = 262144 // 256 GiB
)

var (
	// nameRe allows lowercase DNS-label-compliant names up to 63 chars.
	nameRe = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)

	// imageURLRe matches URLs with a scheme (http://, https://, docker://, etc.).
	imageURLRe = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9+.-]*://`)
)

// ---------------------------------------------------------------------------
// Server
// ---------------------------------------------------------------------------

// VMManagerServer implements the generated pb.VMManagerServer interface.
type VMManagerServer struct {
	pb.UnimplementedVMManagerServer

	kvClient  *kubevirt.Client
	queries   *database.Queries
	tmpl      *template.Engine
	gatewayIP string
	dnsServer string
}

// New creates a VMManagerServer wired to SQLC queries, the KubeVirt client,
// and the YAML template engine. Gateway and DNS values for cloud-init network
// config are auto-detected from the host at startup (with GATEWAY_IP and
// DNS_SERVER env var overrides).
func New(kv *kubevirt.Client, q *database.Queries, tmpl *template.Engine) *VMManagerServer {
	return &VMManagerServer{
		kvClient:  kv,
		queries:   q,
		tmpl:      tmpl,
		gatewayIP: detectGateway(),
		dnsServer: detectDNS(),
	}
}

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
		CloudInitUserData:    renderCloudInitUserData(req.GetName(), req.GetIpAddress()),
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
			Id:                 vmIDString(created),
			Name:               req.GetName(),
			Namespace:          ns,
			CpuCores:           cpu,
			MemoryMib:          mem,
			IpAddress:          ip,
			CloudInitImageUrl:  imageURL,
			State:              pb.VMState_VM_STATE_PENDING,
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
		_ = s.queries.UpdateVMStatus(ctx, &database.UpdateVMStatusParams{
			Name:      name,
			Namespace: ns,
			Status:    printableStatus,
			IpAddress: ip,
		})
	}()

	return &pb.GetVMResponse{
		Vm: &pb.VirtualMachine{
			Id:                 vmID,
			Name:               name,
			Namespace:          ns,
			CpuCores:           cpu,
			MemoryMib:          mem,
			IpAddress:          ip,
			CloudInitImageUrl:  imageURL,
			State:              parseVMState(printableStatus),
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
		CloudInitUserData:    renderCloudInitUserData(name, ip),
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
			Id:                 existing.ID.String(),
			Name:               name,
			Namespace:          ns,
			CpuCores:           cpu,
			MemoryMib:          mem,
			IpAddress:          ip,
			CloudInitImageUrl:  imageURL,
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

	_ = s.queries.UpdateVMStatus(ctx, &database.UpdateVMStatusParams{
		Name:      name,
		Namespace: ns,
		Status:    pb.VMState_VM_STATE_STARTING.String(),
	})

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

	_ = s.queries.UpdateVMStatus(ctx, &database.UpdateVMStatusParams{
		Name:      name,
		Namespace: ns,
		Status:    pb.VMState_VM_STATE_STOPPING.String(),
	})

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

	_ = s.queries.UpdateVMStatus(ctx, &database.UpdateVMStatusParams{
		Name:      name,
		Namespace: ns,
		Status:    pb.VMState_VM_STATE_RESTARTING.String(),
	})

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
	_ = s.queries.UpdateVMStatus(ctx, &database.UpdateVMStatusParams{
		Name:      name,
		Namespace: ns,
		Status:    pb.VMState_VM_STATE_DELETING.String(),
	})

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

// ======================================================================
// CreateImage
// ======================================================================

func (s *VMManagerServer) CreateImage(ctx context.Context, req *pb.CreateImageRequest) (*pb.CreateImageResponse, error) {
	imageURL := strings.TrimSpace(req.GetImageUrl())
	if imageURL == "" {
		return nil, status.Error(codes.InvalidArgument, "image_url is required")
	}
	if isImageName(imageURL) {
		return nil, status.Error(codes.InvalidArgument,
			"image_url must be a full URL (http://, https://, docker://), got a bare name")
	}

	ns := sanitizeNamespace(req.GetNamespace())
	name := strings.TrimSpace(req.GetName())
	if name == "" {
		name = deriveImageNameFromURL(imageURL)
	}
	if err := validateName(name); err != nil {
		return nil, err
	}

	storageSize := strings.TrimSpace(req.GetStorageSize())
	if storageSize == "" {
		storageSize = defaultStorageSize
	}

	// Render and apply the DataVolume.
	dvYAML, err := s.tmpl.RenderDataVolume(template.DataVolumeTemplateData{
		ImageName:   name,
		Namespace:   ns,
		ImageURL:    imageURL,
		StorageSize: storageSize,
	})
	if err != nil {
		return nil, status.Errorf(codes.Internal, "render DataVolume template: %v", err)
	}
	if _, _, err := s.kvClient.ApplyDataVolume(ctx, dvYAML); err != nil {
		return nil, status.Errorf(codes.Internal, "apply DataVolume: %v", err)
	}

	// Persist image record.
	if err := s.queries.UpsertImage(ctx, &database.UpsertImageParams{
		Name:        name,
		Namespace:   ns,
		ImageUrl:    imageURL,
		StorageSize: storageSize,
		Phase:       "ImportScheduled",
		Progress:    "",
		SizeBytes:   0,
	}); err != nil {
		return nil, status.Errorf(codes.Internal, "persist image inventory: %v", err)
	}

	return &pb.CreateImageResponse{
		Image: &pb.Image{
			Name:        name,
			Namespace:   ns,
			ImageUrl:    imageURL,
			StorageSize: storageSize,
			Phase:       "ImportScheduled",
			Progress:    "",
			SizeBytes:   0,
		},
	}, nil
}

// ======================================================================
// ListImages
// ======================================================================

func (s *VMManagerServer) ListImages(ctx context.Context, req *pb.ListImagesRequest) (*pb.ListImagesResponse, error) {
	ns := sanitizeNamespaceOpt(req.GetNamespace())

	var images []*database.Image
	var err error
	if ns == "" {
		images, err = s.queries.ListImages(ctx)
	} else {
		images, err = s.queries.ListImagesByNamespace(ctx, ns)
	}
	if err != nil {
		return nil, status.Errorf(codes.Internal, "list images: %v", err)
	}

	var pbImages []*pb.Image
	for _, img := range images {
		pbImages = append(pbImages, &pb.Image{
			Name:        img.Name,
			Namespace:   img.Namespace,
			ImageUrl:    img.ImageUrl,
			StorageSize: img.StorageSize,
			Phase:       img.Phase,
			Progress:    img.Progress,
			SizeBytes:   img.SizeBytes,
		})
	}

	return &pb.ListImagesResponse{Images: pbImages}, nil
}

// ======================================================================
// DeleteImage
// ======================================================================

func (s *VMManagerServer) DeleteImage(ctx context.Context, req *pb.DeleteImageRequest) (*pb.DeleteImageResponse, error) {
	if err := validateName(req.GetName()); err != nil {
		return nil, err
	}
	ns := sanitizeNamespace(req.GetNamespace())

	if err := s.kvClient.DeleteDataVolume(ctx, req.GetName(), ns); err != nil {
		return nil, status.Errorf(codes.Internal, "delete DataVolume %s/%s: %v", ns, req.GetName(), err)
	}

	if err := s.queries.DeleteImage(ctx, &database.DeleteImageParams{
		Name: req.GetName(), Namespace: ns,
	}); err != nil {
		return &pb.DeleteImageResponse{
			Success: true,
			Message: fmt.Sprintf("DataVolume deleted but inventory cleanup failed: %v", err),
		}, nil
	}

	return &pb.DeleteImageResponse{
		Success: true,
		Message: fmt.Sprintf("Image %s/%s deleted", ns, req.GetName()),
	}, nil
}

// ======================================================================
// ListPods
// ======================================================================

func (s *VMManagerServer) ListPods(ctx context.Context, req *pb.ListPodsRequest) (*pb.ListPodsResponse, error) {
	ns := sanitizeNamespaceOpt(req.GetNamespace())

	pods, err := s.kvClient.ListPods(ctx, ns)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "list pods: %v", err)
	}

	var pbPods []*pb.Pod
	for _, pod := range pods {
		age := time.Since(pod.CreationTimestamp.Time).Round(time.Second).String()

		// Derive the VM name from the pod label.
		vmName := ""
		if v, ok := pod.Labels["vm.kubevirt.io/name"]; ok {
			vmName = v
		}

		pbPods = append(pbPods, &pb.Pod{
			Name:      pod.Name,
			Namespace: pod.Namespace,
			Status:    string(pod.Status.Phase),
			Node:      pod.Spec.NodeName,
			Age:       age,
			VmName:    vmName,
		})
	}

	return &pb.ListPodsResponse{Pods: pbPods}, nil
}

// ======================================================================
// helpers
// ======================================================================

func validateName(name string) error {
	if name == "" {
		return status.Error(codes.InvalidArgument, "name is required")
	}
	if !nameRe.MatchString(name) {
		return status.Errorf(codes.InvalidArgument,
			"name %q must be a valid DNS-1123 label", name)
	}
	return nil
}

func sanitizeNamespace(ns string) string {
	ns = strings.TrimSpace(ns)
	if ns == "" {
		return defaultNamespace
	}
	return ns
}

// sanitizeNamespaceOpt returns an empty string if no namespace is specified,
// signalling "all namespaces" to downstream queries.
func sanitizeNamespaceOpt(ns string) string {
	return strings.TrimSpace(ns)
}

func sanitizeIP(ip string) string {
	return strings.TrimSpace(ip)
}

// isImageName returns true when the given string looks like a bare DataVolume
// name (no :// scheme), as opposed to a full URL.
func isImageName(s string) bool {
	return !imageURLRe.MatchString(s)
}

// deriveImageName creates a deterministic, DNS-safe name for the base
// DataVolume from the image URL.
func deriveImageName(vmName, imageURL string) string {
	return deriveImageNameFromURL(imageURL)
}

// deriveImageNameFromURL creates a DNS-safe DataVolume name from an image URL.
func deriveImageNameFromURL(imageURL string) string {
	parts := strings.Split(imageURL, "/")
	fileName := parts[len(parts)-1]
	fileName = strings.TrimSuffix(fileName, ".img")
	fileName = strings.TrimSuffix(fileName, ".qcow2")
	fileName = strings.TrimSuffix(fileName, ".raw")
	fileName = strings.ToLower(fileName)
	return fmt.Sprintf("img-%s", sanitizeDNSLabel(fileName))
}

func sanitizeDNSLabel(s string) string {
	s = strings.ToLower(s)
	s = replaceNonDNS(s)
	if len(s) > 63 {
		s = s[:63]
	}
	s = strings.Trim(s, "-")
	if s == "" {
		return "x"
	}
	return s
}

func replaceNonDNS(s string) string {
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' {
			b.WriteRune(r)
		} else {
			b.WriteByte('-')
		}
	}
	return b.String()
}

func renderCloudInitUserData(hostname, ip string) string {
	var b strings.Builder
	b.WriteString("            userData: |\n")
	b.WriteString("              #cloud-config\n")
	b.WriteString(fmt.Sprintf("              hostname: %s\n", hostname))
	b.WriteString("              users:\n")
	b.WriteString("                - name: ubuntu\n")
	b.WriteString("                  sudo: ALL=(ALL) NOPASSWD:ALL\n")
	b.WriteString("                  groups: sudo\n")
	b.WriteString("                  shell: /bin/bash\n")
	b.WriteString("                  lock_passwd: false\n")
	b.WriteString("              chpasswd:\n")
	b.WriteString("                list: |\n")
	b.WriteString("                  ubuntu:ubuntu\n")
	b.WriteString("                expires: false\n")
	b.WriteString("              ssh_pwauth: True\n")
	b.WriteString("              package_update: true\n")
	b.WriteString("              package_upgrade: false\n")
	b.WriteString("              packages:\n")
	b.WriteString("                - qemu-guest-agent\n")
	b.WriteString("              runcmd:\n")
	b.WriteString("                - systemctl enable --now qemu-guest-agent\n")
	return b.String()
}

func (s *VMManagerServer) renderCloudInitNetworkData(hostname, ip string) string {
	ip = sanitizeIP(ip)
	var b strings.Builder
	b.WriteString("            networkData: |\n")
	b.WriteString("              version: 2\n")
	b.WriteString("              ethernets:\n")
	b.WriteString("                eth0:\n")
	if ip != "" {
		b.WriteString("                  addresses:\n")
		b.WriteString(fmt.Sprintf("                    - %s/24\n", ip))
		b.WriteString(fmt.Sprintf("                  gateway4: %s\n", s.gatewayIP))
		b.WriteString("                  nameservers:\n")
		b.WriteString(fmt.Sprintf("                    addresses: [%s, 1.1.1.1]\n", s.dnsServer))
	} else {
		b.WriteString("                  dhcp4: yes\n")
		b.WriteString("                  dhcp-identifier: mac\n")
	}
	return b.String()
}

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
		Id:                 v.ID.String(),
		Name:               v.Name,
		Namespace:          v.Namespace,
		CpuCores:           v.CpuCores,
		MemoryMib:          v.MemoryMib,
		IpAddress:          v.IpAddress,
		CloudInitImageUrl:  v.ImageUrl,
		State:              parseVMState(v.Status),
	}
}

// resolveVM looks up a VM by ID (UUID string) and returns its name and namespace.
// When id is empty, it falls back to using the provided name and namespace directly.
func (s *VMManagerServer) resolveVM(ctx context.Context, id, name, ns string) (string, string, error) {
	ns = sanitizeNamespace(ns)
	if id != "" {
		uid, err := uuid.Parse(id)
		if err != nil {
			return "", "", status.Errorf(codes.InvalidArgument,
				"invalid id %q: must be a valid UUID", id)
		}
		vm, err := s.queries.GetVMByID(ctx, uid)
		if err != nil {
			return "", "", err
		}
		return vm.Name, vm.Namespace, nil
	}
	if err := validateName(name); err != nil {
		return "", "", err
	}
	return name, ns, nil
}

// vmIDString returns the string representation of a Vm's UUID, or empty string
// if the Vm pointer is nil.
func vmIDString(v *database.Vm) string {
	if v == nil {
		return ""
	}
	return v.ID.String()
}
