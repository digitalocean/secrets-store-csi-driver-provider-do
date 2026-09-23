# secrets-store-csi-driver-provider-do

Secrets Store CSI Driver provider for DigitalOcean Secrets Manager.

Provider name: `do-secrets-manager`

This binary runs as a DaemonSet next to the upstream Secrets Store CSI Driver.
The driver talks to this provider over a Unix socket; the provider fetches
secrets from Secrets Manager via [`godo`](https://github.com/digitalocean/godo)
and returns file contents for the driver to mount into a pod tmpfs volume.

## Features

- gRPC `Version` / `Mount` server
- `SecretProviderClass` parameter parsing
- Secrets Manager client via godo (`godo.Secrets.Get`)

Auth uses a DigitalOcean personal access token (PAT) with permission to read
Secrets Manager secrets.

## Build

```sh
make compile-local
make test
make precommit
```

Cross-compile a Linux image:

```sh
make image-local
```

## Auth (environment)

| Variable | Required | Notes |
| --- | --- | --- |
| `DO_SECRETS_API_BASE_URL` | no | Default `https://api.digitalocean.com`. |
| `DO_API_TOKEN` | one of | DigitalOcean personal access token. |
| `DO_API_TOKEN_FILE` | one of | Path to a file containing the token (preferred in Kubernetes). Overrides `DO_API_TOKEN`. |

## SecretProviderClass shape

```yaml
apiVersion: secrets-store.csi.x-k8s.io/v1
kind: SecretProviderClass
metadata:
  name: do-sm-example
spec:
  provider: do-secrets-manager
  parameters:
    secrets: |
      - secretName: my-secret
        region: nyc3
        fileName: my-secret
        key: password
```

| Field | Required | Notes |
| --- | --- | --- |
| `secretName` | yes | Secrets Manager secret name |
| `region` | yes | e.g. `nyc3` |
| `fileName` | no | Defaults to `secretName` |
| `key` | no | Single values-map key; if omitted, full values JSON |
