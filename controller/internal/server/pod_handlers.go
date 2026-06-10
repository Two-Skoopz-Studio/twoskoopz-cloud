package server

import (
	"context"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pb "github.com/Two-Skoopz-Studio/twoskoopz-cloud/proto/generated/go/vmmanager"
)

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
