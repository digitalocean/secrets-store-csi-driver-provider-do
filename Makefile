GITCOMMIT := ${shell git rev-parse --short=7 HEAD 2>/dev/null}

IMAGE_VERSION ?= v0.1.0
VERSION := $(patsubst v%,%,$(IMAGE_VERSION))

REGISTRY ?= ghcr.io/digitalocean-packages
IMAGE_NAME ?= secrets-store-csi-driver-provider-do
IMAGE_REPO := $(REGISTRY)/$(IMAGE_NAME)
IMAGE_TAG := $(IMAGE_REPO):$(IMAGE_VERSION)

CHART_NAME := csi-secrets-store-provider-do
CHART_DIR := charts/$(CHART_NAME)
CHART_PACKAGE_DIR := target/charts

PKG := github.com/digitalocean/secrets-store-csi-driver-provider-do/internal/server

ifndef LDFLAGS
LDFLAGS := -s -w
endif
LDFLAGS += -X $(PKG).runtimeVersion=$(VERSION)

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
	mkdir -p target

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
	go build -ldflags "$(LDFLAGS)" -o target/csi-provider ./cmd/csi-provider

# linux/amd64 for published images (override GOARCH for local image-local).
GOOS ?= linux
GOARCH ?= amd64

.PHONY: compile
compile: target
	CGO_ENABLED=0 GOOS=$(GOOS) GOARCH=$(GOARCH) go build -ldflags "$(LDFLAGS)" -o target/csi-provider ./cmd/csi-provider

.PHONY: image-local
image-local: GOARCH=$(shell go env GOARCH)
image-local: compile
	docker build -t do-secrets-manager-csi-provider:local .

.PHONY: image
image: compile
	docker build -t $(IMAGE_TAG) .

.PHONY: push
push: image
	docker push $(IMAGE_TAG)

.PHONY: helm-deps
helm-deps:
	# Chart.lock + charts/*.tgz are committed; only fetch when missing.
	@if ls "$(CHART_DIR)"/charts/*.tgz >/dev/null 2>&1; then \
		printf 'Using vendored chart dependencies in %s/charts\n' "$(CHART_DIR)"; \
	else \
		helm dependency update $(CHART_DIR); \
	fi

.PHONY: helm-deps-update
helm-deps-update:
	helm dependency update $(CHART_DIR)

.PHONY: helm-lint
helm-lint: helm-deps
	helm lint $(CHART_DIR) --set provider.doApiToken=do-secrets-manager-token

.PHONY: manifests
manifests: helm-deps
	@mkdir -p deployment
	helm template csi-secrets-store-provider-do $(CHART_DIR) \
		--namespace kube-system \
		--set secrets-store-csi-driver.install=false \
		--set provider.doApiToken=do-secrets-manager-token \
		--set image.tag=$(IMAGE_VERSION) \
		> deployment/provider-do-installer.yaml

.PHONY: helm-package
helm-package: helm-deps
	@mkdir -p $(CHART_PACKAGE_DIR)
	helm package $(CHART_DIR) --destination $(CHART_PACKAGE_DIR) --version $(VERSION) --app-version $(VERSION)

.PHONY: e2e
e2e:
	./test/e2e/run.sh
