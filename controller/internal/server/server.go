// Package server implements the VMManager gRPC service. It orchestrates
// KubeVirt operations and persists inventory state to PostgreSQL via SQLC-
// generated queries.
package server

import (
	"context"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/Two-Skoopz-Studio/twoskoopz-cloud/controller/internal/database"
	"github.com/Two-Skoopz-Studio/twoskoopz-cloud/controller/internal/kubevirt"
	"github.com/Two-Skoopz-Studio/twoskoopz-cloud/controller/internal/template"
	pb "github.com/Two-Skoopz-Studio/twoskoopz-cloud/proto/generated/go/vmmanager"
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

// ---------------------------------------------------------------------------
// helpers
// ---------------------------------------------------------------------------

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
