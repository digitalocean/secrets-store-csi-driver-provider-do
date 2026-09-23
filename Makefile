GITCOMMIT := ${shell git rev-parse --short=7 HEAD 2>/dev/null}

ifndef LDFLAGS
LDFLAGS := -s -w
endif

BASE_IMAGE ?= digitalocean/secrets-store-csi-driver-provider-do
IMAGE_URL := ${BASE_IMAGE}:${GITCOMMIT}

SHELL=/bin/bash -eo pipefail

# Use the checked-in vendor directory.
GOFLAGS := -mod=vendor
export GOFLAGS

.PHONY: precommit
precommit: clean format lint test compile-local
	@printf '\033[92m==>\033[0m Ready to commit!\n'

.PHONY: clean
clean:
	rm -rf target

target:
	mkdir target

.PHONY: format
format:
	golangci-lint fmt ./...

.PHONY: lint
lint:
	golangci-lint run ./...

.PHONY: test
test:
	CGO_ENABLED=1 go test -race -cover ./...

.PHONY: vendor
vendor:
	GOFLAGS= go mod vendor

.PHONY: compile-local
compile-local: target
	go build -ldflags "${LDFLAGS}" -o target/csi-provider ./cmd/csi-provider

# Native GOARCH for local Linux image builds (arm64 or amd64 hosts).
GOOS ?= linux
GOARCH ?= $(shell go env GOARCH)

.PHONY: compile
compile: target
	CGO_ENABLED=0 GOOS=${GOOS} GOARCH=${GOARCH} go build -ldflags "${LDFLAGS}" -o target/csi-provider ./cmd/csi-provider

.PHONY: image-local
image-local: compile
	docker build -t do-secrets-manager-csi-provider:local .
