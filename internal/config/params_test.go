package config

import (
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestParseMountAttributes(t *testing.T) {
	t.Parallel()

	attrs := `{
		"secrets": "- secretName: csi-demo\n  region: nyc3\n  fileName: demo-secret\n  key: password\n"
	}`

	got, err := ParseMountAttributes(attrs, "420")
	if err != nil {
		t.Fatalf("ParseMountAttributes: %v", err)
	}

	want := &MountParams{
		Secrets: []SecretRef{{
			SecretName: "csi-demo",
			Region:     "nyc3",
			FileName:   "demo-secret",
			Key:        "password",
		}},
		FilePermission: 420,
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Fatalf("MountParams mismatch (-want +got):\n%s", diff)
	}
}

func TestParseMountAttributesDefaultsFileName(t *testing.T) {
	t.Parallel()

	attrs := `{
		"secrets": "- secretName: my-secret\n  region: sfo3\n"
	}`

	got, err := ParseMountAttributes(attrs, "")
	if err != nil {
		t.Fatalf("ParseMountAttributes: %v", err)
	}
	if got.Secrets[0].FileName != "my-secret" {
		t.Fatalf("FileName = %q, want my-secret", got.Secrets[0].FileName)
	}
	if got.FilePermission != 0o644 {
		t.Fatalf("FilePermission = %o, want 0644", got.FilePermission)
	}
}

func TestParseMountAttributesMissingSecrets(t *testing.T) {
	t.Parallel()

	_, err := ParseMountAttributes(`{}`, "420")
	if err == nil {
		t.Fatal("expected error for missing secrets parameter")
	}
}

func TestParseMountAttributesRejectsAbsoluteFileName(t *testing.T) {
	t.Parallel()

	attrs := `{
		"secrets": "- secretName: my-secret\n  region: nyc3\n  fileName: /etc/passwd\n"
	}`
	_, err := ParseMountAttributes(attrs, "420")
	if err == nil {
		t.Fatal("expected error for absolute fileName")
	}
}

func TestParseMountAttributesRejectsInjectedSecretName(t *testing.T) {
	t.Parallel()

	attrs := `{
		"secrets": "- secretName: foo/../../v2/account\n  region: nyc3\n"
	}`
	_, err := ParseMountAttributes(attrs, "420")
	if err == nil {
		t.Fatal("expected error for path-injected secretName")
	}
}

func TestParseMountAttributesRejectsUnknownRegion(t *testing.T) {
	t.Parallel()

	attrs := `{
		"secrets": "- secretName: my-secret\n  region: us-east-1\n"
	}`
	_, err := ParseMountAttributes(attrs, "420")
	if err == nil {
		t.Fatal("expected error for unknown region")
	}
}
