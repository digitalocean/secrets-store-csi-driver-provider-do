package config

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	// MaxSecretNameLength is the maximum length of a secret name, matching
	// Secrets Manager.
	MaxSecretNameLength = 512
	// platformPathSegment is reserved in secret names for platform material.
	platformPathSegment = "__do_platform__"
)

// ErrInvalidName is returned when a secret name fails validation.
var ErrInvalidName = errors.New("invalid secret name")

// ErrInvalidRegion is returned when a region fails validation.
var ErrInvalidRegion = errors.New("invalid region")

// validRegions is the allowlist of Secrets Manager region slugs.
var validRegions = []string{
	"sgp1", "syd1", "atl1", "blr1", "lon1", "nyc3", "mkc1", "mem1",
	"ams2", "ams3", "nyc2", "fra1", "sfo1", "sfo2", "nyc1", "ric1",
	"tor1", "sfo3",
}

// ValidateSecretName checks that name is a valid Secrets Manager secret name.
// A valid name must begin with a letter, contain no empty path segments, must not
// contain "..", and use only alphanumeric characters, hyphens, underscores, dots,
// and slashes within each segment.
func ValidateSecretName(name string) error {
	if name == "" {
		return fmt.Errorf("%w: must not be empty", ErrInvalidName)
	}
	if len(name) > MaxSecretNameLength {
		return fmt.Errorf("%w: must not exceed %d characters", ErrInvalidName, MaxSecretNameLength)
	}

	first, _ := utf8.DecodeRuneInString(name)
	if !unicode.IsLetter(first) {
		return fmt.Errorf("%w: must begin with a letter", ErrInvalidName)
	}

	for _, r := range name {
		if !isValidSegmentRune(r) {
			return fmt.Errorf("%w: segment %q contains invalid character %q; allowed: alphanumeric, '-', '_', '.', '/'", ErrInvalidName, name, r)
		}
	}

	if strings.Contains(name, "..") {
		return fmt.Errorf("%w: must not contain \"..\"", ErrInvalidName)
	}
	for _, seg := range strings.Split(name, "/") {
		if seg == "" {
			return fmt.Errorf("%w: must not contain empty path segments", ErrInvalidName)
		}
		if seg == platformPathSegment {
			return fmt.Errorf("%w: %q is a reserved path segment", ErrInvalidName, platformPathSegment)
		}
	}
	if name == platformPathSegment {
		return fmt.Errorf("%w: %q is a reserved name", ErrInvalidName, platformPathSegment)
	}
	return nil
}

// ValidateRegion checks that region is a known Secrets Manager region slug.
func ValidateRegion(region string) error {
	if region == "" {
		return fmt.Errorf("%w: must not be empty", ErrInvalidRegion)
	}
	if !slices.Contains(validRegions, region) {
		return fmt.Errorf("%w: %q is not a supported region", ErrInvalidRegion, region)
	}
	return nil
}

func isValidSegmentRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '_' || r == '.' || r == '/'
}
