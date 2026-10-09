# secrets-store-csi-driver-provider-do

Secrets Store CSI Driver provider for DigitalOcean Secrets Manager.

## Features

- Mount secrets that are stored in DigitalOcean Secrets Manager to pods
- Supports sync with Kubernetes Secrets
- Supports automatic rotation of secrets

## Prerequisites

- Kubernetes 1.21+
- A DigitalOcean personal access token (PAT) that can read Secrets Manager secrets
- Helm 3.x

DigitalOcean Kubernetes is the primary tested platform, however the provider should work on any Kubernetes cluster
that can reach `api.digitalocean.com`. It is not installed on DigitalOcean Kubernetes clusters by default.

## Install with Helm (preferred)

### 1. Create the API token Secret

The chart does **not** create the DigitalOcean PAT that is used to fetch secrets. You should limit the scopes that this PAT has access to (Ideally only `secrets:read`). Create it in the install namespace (default `kube-system`):

```sh
kubectl create secret generic do-secrets-manager-token \
  --from-literal=token="YOUR_DO_API_TOKEN" \
  -n kube-system
```

### 2. Install the chart

By default the chart installs the upstream Secrets Store CSI Driver.

```sh
helm install csi-secrets-store-provider-do \
  oci://ghcr.io/digitalocean-packages/csi-secrets-store-provider-do \
  --version 0.1.0 \
  -n kube-system \
  --set provider.doApiToken=do-secrets-manager-token
```

If the driver is already installed:

```sh
helm install csi-secrets-store-provider-do \
  oci://ghcr.io/digitalocean-packages/csi-secrets-store-provider-do \
  --version 0.1.0 \
  -n kube-system \
  --set provider.doApiToken=do-secrets-manager-token \
  --set secrets-store-csi-driver.install=false
```

## Install with kubectl

1. Install the [Secrets Store CSI Driver](https://secrets-store-csi-driver.sigs.k8s.io/getting-started/installation) if it is not already present.
2. Create the token Secret (same as above).
3. Apply the provider DaemonSet:

```sh
kubectl apply -f https://raw.githubusercontent.com/digitalocean/secrets-store-csi-driver-provider-do/v0.1.0/deployment/provider-do-installer.yaml
```

The checked-in manifest expects a Secret named `do-secrets-manager-token` in `kube-system` with key `token`.

## SecretProviderClass

To make secrets available to pods, you first need to create a SecretProviderClass. The class defines the name, region, and key you would like to fetch from Secrets Manager. An example provider class that pulls a password from a secret called `my-secret` in nyc3:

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
| `key` | no | extract the value associated with this key. If not provided it returns the full json container |

To mount a secret to a pod, you need to add a volume to a container definition.
Example pod volume:

```yaml
volumes:
  - name: secrets-store
    csi:
      driver: secrets-store.csi.k8s.io
      readOnly: true
      volumeAttributes:
        secretProviderClass: do-sm-example
```

## Auth model and limitations

Auth uses a DigitalOcean personal access token mounted into the provider DaemonSet via `DO_API_TOKEN_FILE` (from `provider.doApiToken`). 

**Known limitation:** the token is cluster-wide (one Secret for the DaemonSet). Per-namespace credentials and workload identity are not supported in 0.1.x.

| Variable | Required | Notes |
| --- | --- | --- |
| `DO_API_TOKEN_FILE` | one of | Path to a file containing the token (used by the chart/YAML). |
| `DO_API_TOKEN` | one of | Inline token (local/dev). |
| `DO_SECRETS_API_BASE_URL` | no | Default `https://api.digitalocean.com`. |

## Upgrade

To upgrade with helm, bump the chart version and image tag:

```sh
helm upgrade csi-secrets-store-provider-do \
  oci://ghcr.io/digitalocean-packages/csi-secrets-store-provider-do \
  --version 0.1.0 \
  -n kube-system \
  --set provider.doApiToken=do-secrets-manager-token
```

For YAML installs, re-apply the manifest from the target release tag.

## Troubleshooting

### Pod stuck in `ContainerCreating` or the volume mount fails

Confirm the provider DaemonSet is running on the same node as the workload:

```sh
kubectl -n kube-system get daemonset csi-secrets-store-provider-do
kubectl -n kube-system get pods -l app=csi-secrets-store-provider-do -o wide
```

The Secrets Store CSI Driver talks to this provider over a Unix socket on the node. On the node (or via a debug pod with hostPath access), check that the socket exists:

```sh
ls -l /var/run/secrets-store-csi-providers/do-secrets-manager.sock
```

Also check the CSI driver pods and the failing workload events:

```sh
kubectl -n kube-system logs -l app=secrets-store-csi-driver --tail=100
kubectl describe pod <workload-pod> -n <namespace>
```

### Auth errors (`auth required`, HTTP 401)

The provider reads a DigitalOcean PAT from a Kubernetes Secret referenced by `provider.doApiToken` (key `provider.doApiTokenKey`, default `token`). Verify the Secret exists in the install namespace and that the chart/values point at the right name and key:

```sh
kubectl -n kube-system get secret do-secrets-manager-token
kubectl -n kube-system get daemonset csi-secrets-store-provider-do -o yaml | grep -A5 DO_API_TOKEN_FILE
```

Confirm the PAT can read Secrets Manager:

```sh
curl -sS -o /dev/null -w "%{http_code}\n" \
  -H "Authorization: Bearer $DO_API_TOKEN" \
  "https://api.digitalocean.com/v2/security/secrets/<secret-name>?region=<region>"
```

A `200` means the token and secret coordinates are valid. A `401`/`403` usually means the token is wrong or lacks access. A `404` means the secret name/region do not match.

### Secret not found

Check that the `SecretProviderClass` `secretName` and `region` match a secret that exists in Secrets Manager:

```sh
kubectl get secretproviderclass -n <namespace> -o yaml
```

### Provider pods not ready

Inspect the provider logs and the liveness endpoint. The DaemonSet probes `GET /health/ready` on port `8989`:

```sh
kubectl -n kube-system logs -l app=csi-secrets-store-provider-do --tail=100
kubectl -n kube-system describe pod -l app=csi-secrets-store-provider-do
```

## Develop

To build the image locally run:
```sh
make compile-local
make test
make precommit
make image-local
```

Generate kubectl YAML from the Helm chart:

```sh
make manifests
```

Run kind e2e against the real Secrets Manager API:

```sh
export DO_API_TOKEN=...
export E2E_SM_SECRET_NAME=your-test-secret
export E2E_SM_REGION=nyc3          # optional, default nyc3
export E2E_SM_KEY=password         # optional, default password
make e2e
```

### Release notes for maintainers

Tag `vX.Y.Z` triggers `.github/workflows/release.yaml`, which will:
- build and push the provider container to `ghcr.io/digitalocean-packages/secrets-store-csi-driver-provider-do:vX.Y.Z`
- Push the helm chart to `oci://ghcr.io/digitalocean-packages/csi-secrets-store-provider-do:X.Y.Z`
-. Attache `deployment/provider-do-installer.yaml` to the GitHub Release

