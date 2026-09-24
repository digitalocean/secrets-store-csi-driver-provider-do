package smclient

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/digitalocean/secrets-store-csi-driver-provider-do/internal/config"
)

func TestFetchBearerAuth(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v2/security/secrets/csi-demo" {
			t.Fatalf("path = %q", r.URL.Path)
		}
		if r.URL.Query().Get("region") != "nyc3" {
			t.Fatalf("region = %q", r.URL.Query().Get("region"))
		}
		if got := r.Header.Get("Authorization"); got != "Bearer tok-123" {
			t.Fatalf("Authorization = %q", got)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"secret":  "csi-demo",
			"region":  "nyc3",
			"version": 7,
			"values":  map[string]string{"password": "s3cret"},
		})
	}))
	t.Cleanup(srv.Close)

	c, err := New(Config{BaseURL: srv.URL, Token: "tok-123", HTTPClient: srv.Client()})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	values, version, err := c.Fetch(context.Background(), config.SecretRef{
		SecretName: "csi-demo",
		Region:     "nyc3",
	})
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if version != "7" {
		t.Fatalf("version = %q, want 7", version)
	}
	if values["password"] != "s3cret" {
		t.Fatalf("values = %#v", values)
	}
}

func TestFetchRetriesTransientFailure(t *testing.T) {
	t.Parallel()

	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hits.Add(1) == 1 {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		if got := r.Header.Get("Authorization"); got != "Bearer tok" {
			t.Errorf("Authorization = %q", got)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"version": 3,
			"values":  map[string]string{"password": "s3cret"},
		})
	}))
	t.Cleanup(srv.Close)

	c, err := New(Config{BaseURL: srv.URL, Token: "tok", HTTPClient: srv.Client()})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	values, version, err := c.Fetch(context.Background(), config.SecretRef{
		SecretName: "csi-demo",
		Region:     "nyc3",
	})
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if hits.Load() != 2 {
		t.Fatalf("requests = %d, want 2", hits.Load())
	}
	if version != "3" || values["password"] != "s3cret" {
		t.Fatalf("version = %q, values = %#v", version, values)
	}
}

func TestFetchHTTPError(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_ = json.NewEncoder(w).Encode(map[string]string{"id": "not_found", "message": "secret not found"})
	}))
	t.Cleanup(srv.Close)

	c, err := New(Config{BaseURL: srv.URL, Token: "tok", HTTPClient: srv.Client()})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	_, _, err = c.Fetch(context.Background(), config.SecretRef{SecretName: "missing", Region: "nyc3"})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestNewRequiresAuth(t *testing.T) {
	t.Parallel()
	_, err := New(Config{BaseURL: "http://example.com"})
	if err == nil {
		t.Fatal("expected auth error")
	}
}

func TestNewFromEnvTokenFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "token")
	if err := os.WriteFile(path, []byte("  file-token \n"), 0o600); err != nil {
		t.Fatal(err)
	}

	t.Setenv("DO_SECRETS_API_BASE_URL", "https://api.example.com")
	t.Setenv("DO_API_TOKEN", "env-token")
	t.Setenv("DO_API_TOKEN_FILE", path)

	c, err := NewFromEnv()
	if err != nil {
		t.Fatalf("NewFromEnv: %v", err)
	}
	if c == nil || c.secrets == nil {
		t.Fatal("expected configured secrets service")
	}
}

func TestFetchEncodesSecretName(t *testing.T) {
	t.Parallel()

	var sawPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sawPath = r.URL.EscapedPath()
		_ = json.NewEncoder(w).Encode(map[string]any{
			"version": 1,
			"values":  map[string]string{"a": "b"},
		})
	}))
	t.Cleanup(srv.Close)

	c, err := New(Config{BaseURL: srv.URL, Token: "tok", HTTPClient: srv.Client()})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	_, _, err = c.Fetch(context.Background(), config.SecretRef{SecretName: "foo bar", Region: "nyc3"})
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if sawPath != "/v2/security/secrets/foo%20bar" {
		t.Fatalf("escaped path = %q, want /v2/security/secrets/foo%%20bar", sawPath)
	}
}
