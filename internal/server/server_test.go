package server

import (
	"context"
	"errors"
	"testing"

	pb "sigs.k8s.io/secrets-store-csi-driver/provider/v1alpha1"

	"github.com/digitalocean/secrets-store-csi-driver-provider-do/internal/config"
)

type stubFetcher struct {
	values  map[string]string
	version string
	err     error
}

func (f stubFetcher) Fetch(context.Context, config.SecretRef) (map[string]string, string, error) {
	return f.values, f.version, f.err
}

const publishSecrets = `{"doApiToken":"pat-123"}`

func TestVersion(t *testing.T) {
	t.Parallel()

	s := New(nil)
	resp, err := s.Version(context.Background(), &pb.VersionRequest{})
	if err != nil {
		t.Fatalf("Version: %v", err)
	}
	if resp.RuntimeName != config.ProviderName {
		t.Fatalf("RuntimeName = %q, want %q", resp.RuntimeName, config.ProviderName)
	}
}

func TestMountRequiresPublishSecrets(t *testing.T) {
	t.Parallel()

	s := New(nil)
	s.fetcher = stubFetcher{
		values:  map[string]string{"password": "s3cret"},
		version: "3",
	}
	attrs := `{"secrets":"- secretName: csi-demo\n  region: nyc3\n"}`
	_, err := s.Mount(context.Background(), &pb.MountRequest{
		Attributes: attrs,
		Permission: "420",
	})
	if err == nil {
		t.Fatal("expected error when nodePublishSecretRef secrets are missing")
	}
}

func TestMountFetchesAndReturnsFiles(t *testing.T) {
	t.Parallel()

	s := New(nil)
	s.fetcher = stubFetcher{
		values:  map[string]string{"password": "s3cret"},
		version: "3",
	}
	attrs := `{"secrets":"- secretName: csi-demo\n  region: nyc3\n  fileName: demo\n  key: password\n"}`

	resp, err := s.Mount(context.Background(), &pb.MountRequest{
		Attributes: attrs,
		Secrets:    publishSecrets,
		Permission: "420",
		TargetPath: "/mnt/secrets-store",
	})
	if err != nil {
		t.Fatalf("Mount: %v", err)
	}
	if len(resp.Files) != 1 {
		t.Fatalf("files = %d, want 1", len(resp.Files))
	}
	if string(resp.Files[0].Contents) != "s3cret" {
		t.Fatalf("contents = %q, want s3cret", resp.Files[0].Contents)
	}
	if resp.ObjectVersion[0].Version != "3" {
		t.Fatalf("version = %q, want 3", resp.ObjectVersion[0].Version)
	}
}

func TestMountPropagatesFetchError(t *testing.T) {
	t.Parallel()

	s := New(nil)
	s.fetcher = stubFetcher{err: errors.New("boom")}
	attrs := `{"secrets":"- secretName: csi-demo\n  region: nyc3\n"}`
	_, err := s.Mount(context.Background(), &pb.MountRequest{
		Attributes: attrs,
		Secrets:    publishSecrets,
		Permission: "420",
	})
	if err == nil {
		t.Fatal("expected fetch error")
	}
}
