// Package smclient fetches secrets from DigitalOcean Secrets Manager via godo.
package smclient

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/digitalocean/godo"
	"golang.org/x/oauth2"

	"github.com/digitalocean/secrets-store-csi-driver-provider-do/internal/config"
)

const (
	defaultBaseURL = "https://api.digitalocean.com"
	defaultTimeout = 15 * time.Second
	userAgent      = "do-secrets-manager-csi-provider"
	retryMax       = 4
)

// Config configures the Secrets Manager client.
type Config struct {
	// BaseURL is the API origin, e.g. https://api.digitalocean.com.
	BaseURL string
	// Token is a DigitalOcean personal access token.
	Token string
	// HTTPClient overrides the HTTP client used by godo (tests).
	HTTPClient *http.Client
}

// Client implements server.SecretFetcher against Secrets Manager via godo.
type Client struct {
	secrets godo.SecretsService
}

// NewFromEnv builds a client from environment variables.
//
//	DO_SECRETS_API_BASE_URL  (default https://api.digitalocean.com)
//	DO_API_TOKEN             Bearer token for public API
//	DO_API_TOKEN_FILE        optional path to token file (overrides DO_API_TOKEN if set)
func NewFromEnv() (*Client, error) {
	cfg := Config{
		BaseURL: strings.TrimSpace(os.Getenv("DO_SECRETS_API_BASE_URL")),
		Token:   strings.TrimSpace(os.Getenv("DO_API_TOKEN")),
	}
	if path := strings.TrimSpace(os.Getenv("DO_API_TOKEN_FILE")); path != "" {
		b, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("read DO_API_TOKEN_FILE: %w", err)
		}
		cfg.Token = strings.TrimSpace(string(b))
	}
	return New(cfg)
}

// New validates cfg and returns a client backed by godo.
func New(cfg Config) (*Client, error) {
	token := strings.TrimSpace(cfg.Token)
	if token == "" {
		return nil, fmt.Errorf("auth required: set DO_API_TOKEN or DO_API_TOKEN_FILE")
	}

	base := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	if base == "" {
		base = defaultBaseURL
	}

	tokenSource := oauth2.StaticTokenSource(&oauth2.Token{AccessToken: token})
	var httpClient *http.Client
	if cfg.HTTPClient != nil {
		httpClient = &http.Client{
			Timeout: cfg.HTTPClient.Timeout,
			Transport: &oauth2.Transport{
				Source: tokenSource,
				Base:   cfg.HTTPClient.Transport,
			},
		}
	} else {
		httpClient = oauth2.NewClient(context.Background(), tokenSource)
		httpClient.Timeout = defaultTimeout
	}

	doClient, err := godo.New(httpClient,
		godo.SetBaseURL(base),
		godo.SetUserAgent(userAgent),
		godo.WithRetryAndBackoffs(godo.RetryConfig{
			RetryMax: retryMax,
		}),
	)
	if err != nil {
		return nil, fmt.Errorf("create godo client: %w", err)
	}
	return &Client{secrets: doClient.Secrets}, nil
}

// Fetch retrieves one secret's values map and version from Secrets Manager.
func (c *Client) Fetch(ctx context.Context, ref config.SecretRef) (map[string]string, string, error) {
	secret, _, err := c.secrets.Get(ctx, ref.SecretName, ref.Region)
	if err != nil {
		return nil, "", fmt.Errorf("get secret %q (region %q): %w", ref.SecretName, ref.Region, err)
	}
	values := secret.Values
	if values == nil {
		values = map[string]string{}
	}
	return values, strconv.Itoa(secret.Version), nil
}
