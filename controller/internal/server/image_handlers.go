package server

import (
	"context"
	"fmt"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/Two-Skoopz-Studio/twoskoopz-cloud/controller/internal/database"
	"github.com/Two-Skoopz-Studio/twoskoopz-cloud/controller/internal/template"
	pb "github.com/Two-Skoopz-Studio/twoskoopz-cloud/proto/generated/go/vmmanager"
)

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
