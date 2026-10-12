// Package config parses SecretProviderClass parameters for the CSI provider.
package config

import (
	"encoding/json"
	"fmt"
	"path"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

const (
	// ProviderName is the Secrets Store CSI provider identifier used in
	// SecretProviderClass.spec.provider and DaemonSet registration.
	ProviderName = "do-secrets-manager"
	// DoAPITokenKey is the nodePublishSecretRef Secret data key for the DigitalOcean API token.
	DoAPITokenKey = "doApiToken"
)

// SecretRef describes one Secrets Manager secret to mount as a file.
type SecretRef struct {
	// SecretName is the Secrets Manager secret name (path segment in
	// GET /v2/security/secrets/{secret}).
	SecretName string `yaml:"secretName" json:"secretName"`
	// Region is the Secrets Manager region (e.g. nyc3).
	Region string `yaml:"region" json:"region"`
	// FileName is the relative path written into the CSI mount.
	// Defaults to SecretName when empty.
	FileName string `yaml:"fileName" json:"fileName"`
	// Key selects a single entry from the secret's values map. When empty,
	// the entire values map is written as JSON.
	Key string `yaml:"key" json:"key"`
}

// MountParams are the attributes the CSI driver passes into Mount.
type MountParams struct {
	Secrets    []SecretRef
	TargetPath string
	// FilePermission is the mode bits for mounted files (e.g. 0644).
	FilePermission int32
}

// ParsePublishSecrets extracts the DigitalOcean API token from
// MountRequest.Secrets (nodePublishSecretRef data). The Secret must have key doApiToken.
func ParsePublishSecrets(secretsJSON string) (string, error) {
	if strings.TrimSpace(secretsJSON) == "" {
		return "", fmt.Errorf("nodePublishSecretRef is required: mount secrets are empty")
	}

	secrets := map[string]string{}
	if err := json.Unmarshal([]byte(secretsJSON), &secrets); err != nil {
		return "", fmt.Errorf("decode nodePublishSecretRef secrets: %w", err)
	}

	token := strings.TrimSpace(secrets[DoAPITokenKey])
	if token == "" {
		return "", fmt.Errorf("nodePublishSecretRef must contain %s", DoAPITokenKey)
	}
	return token, nil
}

// ParseMountAttributes parses MountRequest.Attributes (JSON string map) plus
// permission into MountParams. SecretProviderClass parameters are expected as:
//
//	parameters:
//	  secrets: |
//	    - secretName: csi-demo
//	      region: nyc3
//	      fileName: csi-demo
//	      key: password
func ParseMountAttributes(attributesJSON, permission string) (*MountParams, error) {
	attrs := map[string]string{}
	if err := json.Unmarshal([]byte(attributesJSON), &attrs); err != nil {
		return nil, fmt.Errorf("decode mount attributes: %w", err)
	}

	secretsYAML, ok := attrs["secrets"]
	if !ok || strings.TrimSpace(secretsYAML) == "" {
		return nil, fmt.Errorf("missing required SecretProviderClass parameter %q", "secrets")
	}

	var refs []SecretRef
	if err := yaml.Unmarshal([]byte(secretsYAML), &refs); err != nil {
		return nil, fmt.Errorf("decode secrets parameter: %w", err)
	}
	if len(refs) == 0 {
		return nil, fmt.Errorf("secrets parameter must list at least one secret")
	}

	for i := range refs {
		if err := normalizeSecretRef(&refs[i]); err != nil {
			return nil, fmt.Errorf("secrets[%d]: %w", i, err)
		}
	}

	mode, err := parsePermission(permission)
	if err != nil {
		return nil, err
	}

	return &MountParams{
		Secrets:        refs,
		TargetPath:     attrs["targetPath"],
		FilePermission: mode,
	}, nil
}

func normalizeSecretRef(ref *SecretRef) error {
	ref.SecretName = strings.TrimSpace(ref.SecretName)
	ref.Region = strings.TrimSpace(ref.Region)
	ref.FileName = strings.TrimSpace(ref.FileName)
	ref.Key = strings.TrimSpace(ref.Key)

	if err := ValidateSecretName(ref.SecretName); err != nil {
		return fmt.Errorf("secretName: %w", err)
	}
	if err := ValidateRegion(ref.Region); err != nil {
		return fmt.Errorf("region: %w", err)
	}
	if ref.FileName == "" {
		ref.FileName = ref.SecretName
	}
	if path.IsAbs(ref.FileName) || strings.Contains(ref.FileName, "..") {
		return fmt.Errorf("fileName %q must be a relative path without '..'", ref.FileName)
	}
	return nil
}

func parsePermission(permission string) (int32, error) {
	if strings.TrimSpace(permission) == "" {
		return 0o644, nil
	}
	n, err := strconv.ParseInt(permission, 10, 32)
	if err != nil {
		return 0, fmt.Errorf("parse file permission %q: %w", permission, err)
	}
	if n < 0 || n > 0o777 {
		return 0, fmt.Errorf("file permission %q out of range", permission)
	}
	return int32(n), nil
}
