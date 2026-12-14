# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Changed

- Update README install examples to use version 0.2.0 (#37)
- Bump `github.com/digitalocean/godo` from 1.243.0 to 1.249.0 (#40)
- Update Go toolchain to 1.27.5 (#41)
- Bump `golang.org/x/net` from v0.62.0 to v0.64.0 (#41)
- Bump `golang.org/x/sys` from v0.49.0 to v0.50.0 (#41)
- Bump `golang.org/x/text` from v0.43.0 to v0.44.0 (#41)

## [0.2.0] - 2026-11-30

### Added

- Changelog tracking notable project changes (#32)
- Example ValidatingAdmissionPolicy to keep the DigitalOcean API token out of application pods (#33)

### Changed

- Run the provider without a ServiceAccount token, without host network, and with the RuntimeDefault seccomp profile (#33)
- Document how to keep the DigitalOcean API token out of application pods (#33)
- Document Apache License and NOTICE in the README (#21)
- Update Go toolchain to 1.27.4 (#24)
- Update CI and release workflows to Helm 4 (#31)
- Bump `sigs.k8s.io/secrets-store-csi-driver` from 1.6.1 to 1.6.2 (#25)
- Bump `github.com/digitalocean/godo` from 1.233.0 to 1.243.0 (#30, #35)
- Bump GitHub Actions dependencies (`helm/kind-action`, `softprops/action-gh-release`, `docker/login-action`, `azure/setup-helm`, `actions/setup-go`) (#22, #26, #28, #29, #34)
- Bump `golang.org/x/oauth2` from 0.37.0 to 0.38.0 (#27)

## [0.1.0] - 2026-11-05

### Added

- Initial DigitalOcean Secrets Manager CSI provider
- Helm chart and kubectl installer manifests, plus CI and release workflows (#7)
- Automatic secret rotation documentation (#8)
- Apache License 2.0

### Changed

- Add retries and backoff on the godo client for 5xx and 429 responses (#6)
- Bump Go modules, GitHub Actions, and CI tool versions (#20)
- Bump `google.golang.org/grpc` from 1.73.0 to 1.83.2 (#3)

### Fixed

- Validate secret name and region to reject path injection (#5)
- Pin kind to v0.33.0 so e2e can detect the node snapshotter and load the correct image architecture (#19)

[Unreleased]: https://github.com/digitalocean/secrets-store-csi-driver-provider-do/compare/v0.2.0...HEAD
[0.2.0]: https://github.com/digitalocean/secrets-store-csi-driver-provider-do/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/digitalocean/secrets-store-csi-driver-provider-do/releases/tag/v0.1.0
