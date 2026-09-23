// Package server implements the Secrets Store CSI provider gRPC service.
package server

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	pb "sigs.k8s.io/secrets-store-csi-driver/provider/v1alpha1"

	"github.com/digitalocean/secrets-store-csi-driver-provider-do/internal/config"
)

const (
	apiVersion     = "v1alpha1"
	runtimeVersion = "0.1.0"
)

// SecretFetcher retrieves secret values from Secrets Manager.
type SecretFetcher interface {
	// Fetch returns the secret values map and a version string for ObjectVersion.
	Fetch(ctx context.Context, ref config.SecretRef) (values map[string]string, version string, err error)
}

// Server implements the Secrets Store CSI provider gRPC service.
type Server struct {
	pb.UnimplementedCSIDriverProviderServer
	log     *slog.Logger
	fetcher SecretFetcher
}

// New returns a provider server. fetcher is required for Mount to succeed.
func New(log *slog.Logger, fetcher SecretFetcher) *Server {
	if log == nil {
		log = slog.Default()
	}
	return &Server{log: log, fetcher: fetcher}
}

// Version reports provider identity to the CSI driver.
func (s *Server) Version(context.Context, *pb.VersionRequest) (*pb.VersionResponse, error) {
	return &pb.VersionResponse{
		Version:        apiVersion,
		RuntimeName:    config.ProviderName,
		RuntimeVersion: runtimeVersion,
	}, nil
}

// Mount validates SecretProviderClass parameters and fetches secrets for the
// CSI driver to write into the pod's tmpfs volume.
func (s *Server) Mount(ctx context.Context, req *pb.MountRequest) (*pb.MountResponse, error) {
	params, err := config.ParseMountAttributes(req.GetAttributes(), req.GetPermission())
	if err != nil {
		return nil, fmt.Errorf("invalid mount attributes: %w", err)
	}

	if s.fetcher == nil {
		return nil, fmt.Errorf("secrets manager fetcher is not configured")
	}

	files := make([]*pb.File, 0, len(params.Secrets))
	versions := make([]*pb.ObjectVersion, 0, len(params.Secrets))

	for _, ref := range params.Secrets {
		values, version, err := s.fetcher.Fetch(ctx, ref)
		if err != nil {
			return nil, fmt.Errorf("fetch secret %q (region %q): %w", ref.SecretName, ref.Region, err)
		}

		contents, err := fileContents(ref, values)
		if err != nil {
			return nil, err
		}

		files = append(files, &pb.File{
			Path:     ref.FileName,
			Mode:     params.FilePermission,
			Contents: contents,
		})
		versions = append(versions, &pb.ObjectVersion{
			Id:      fmt.Sprintf("secrets/%s/%s", ref.Region, ref.SecretName),
			Version: version,
		})
	}

	s.log.Info("mounted secrets", "count", len(files), "target_path", req.GetTargetPath())
	return &pb.MountResponse{
		ObjectVersion: versions,
		Files:         files,
	}, nil
}

func fileContents(ref config.SecretRef, values map[string]string) ([]byte, error) {
	if ref.Key != "" {
		v, ok := values[ref.Key]
		if !ok {
			return nil, fmt.Errorf("secret %q has no key %q", ref.SecretName, ref.Key)
		}
		return []byte(v), nil
	}
	b, err := json.Marshal(values)
	if err != nil {
		return nil, fmt.Errorf("encode secret %q values: %w", ref.SecretName, err)
	}
	return b, nil
}
