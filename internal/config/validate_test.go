package config

import (
	"errors"
	"strings"
	"testing"
)

func TestValidateSecretName(t *testing.T) {
	t.Parallel()

	longButValidPrefix := strings.Repeat("a", MaxSecretNameLength)

	tests := []struct {
		name    string
		in      string
		wantErr string
	}{
		{name: "empty", in: "", wantErr: "must not be empty"},
		{name: "exceeds_max_length", in: longButValidPrefix + "x", wantErr: "must not exceed"},
		{name: "starts_with_digit", in: "1foo", wantErr: "must begin with a letter"},
		{name: "starts_with_dot", in: ".foo", wantErr: "must begin with a letter"},
		{name: "starts_with_slash", in: "/foo", wantErr: "must begin with a letter"},
		{name: "invalid_character", in: "foo@bar", wantErr: "invalid character"},
		{name: "path_injection_dot_dot", in: "foo/../../v2/account", wantErr: "must not contain \"..\""},
		{name: "dot_dot_substring", in: "foo../bar", wantErr: "must not contain \"..\""},
		{name: "empty_path_segment", in: "prod//db", wantErr: "empty path segments"},
		{name: "trailing_slash", in: "prod/", wantErr: "empty path segments"},
		{name: "simple_name", in: "my-secret", wantErr: ""},
		{name: "hierarchical", in: "prod/db/credentials", wantErr: ""},
		{name: "max_length", in: longButValidPrefix, wantErr: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := ValidateSecretName(tt.in)
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("ValidateSecretName(%q) = %v, want nil", tt.in, err)
				}
				return
			}
			if err == nil {
				t.Fatalf("ValidateSecretName(%q) = nil, want error containing %q", tt.in, tt.wantErr)
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("ValidateSecretName(%q) = %v, want error containing %q", tt.in, err, tt.wantErr)
			}
			if !errors.Is(err, ErrInvalidName) {
				t.Fatalf("ValidateSecretName(%q) = %v, want errors.Is ErrInvalidName", tt.in, err)
			}
		})
	}
}

func TestValidateRegion(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		in      string
		wantErr bool
	}{
		{name: "empty", in: "", wantErr: true},
		{name: "unknown", in: "us-east-1", wantErr: true},
		{name: "path_injection", in: "../nyc3", wantErr: true},
		{name: "uppercase", in: "NYC3", wantErr: true},
		{name: "nyc3", in: "nyc3", wantErr: false},
		{name: "sfo3", in: "sfo3", wantErr: false},
		{name: "ams3", in: "ams3", wantErr: false},
		{name: "tor1", in: "tor1", wantErr: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := ValidateRegion(tt.in)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("ValidateRegion(%q) = nil, want error", tt.in)
				}
				if !errors.Is(err, ErrInvalidRegion) {
					t.Fatalf("ValidateRegion(%q) = %v, want errors.Is ErrInvalidRegion", tt.in, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("ValidateRegion(%q) = %v, want nil", tt.in, err)
			}
		})
	}
}
