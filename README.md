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

DigitalOcean Kubernetes is the primary tested platform, however the provider should work on any Kubernetes cluster that can reach `api.digitalocean.com`. It is not installed on DigitalOcean Kubernetes clusters by default.

## Install with Helm (preferred)

### 1. Create the API token Secret

The chart does **not** create the DigitalOcean PAT that is used to fetch secrets. You should limit the scopes that this PAT has access to (Ideally only `secrets:read`). Create it in the same namespace as the application pod. The Secret must have the key `doApiToken`.

```sh
kubectl create secret generic do-secrets-manager-token \
  --from-literal=doApiToken="YOUR_DO_API_TOKEN" \
  -n default
```

If you enable secret rotation on the CSI driver, the Secret also needs this label:

```sh
kubectl label secret do-secrets-manager-token secrets-store.csi.k8s.io/used=true -n default
```

### 2. Install the chart

By default the chart installs the upstream Secrets Store CSI Driver.

```sh
helm install csi-secrets-store-provider-do \
  oci://ghcr.io/digitalocean-packages/csi-secrets-store-provider-do \
  --version 0.1.0 \
  -n kube-system
```

If the driver is already installed:

```sh
helm install csi-secrets-store-provider-do \
  oci://ghcr.io/digitalocean-packages/csi-secrets-store-provider-do \
  --version 0.1.0 \
  -n kube-system \
  --set secrets-store-csi-driver.install=false
```

## Install with kubectl

1. Install the [Secrets Store CSI Driver](https://secrets-store-csi-driver.sigs.k8s.io/getting-started/installation) if it is not already present.
2. Create the token Secret (same as step 1 under Install with Helm).
3. Apply the provider DaemonSet:

```sh
kubectl apply -f https://raw.githubusercontent.com/digitalocean/secrets-store-csi-driver-provider-do/v0.1.0/deployment/provider-do-installer.yaml
```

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
      nodePublishSecretRef:
        name: do-secrets-manager-token
```

`nodePublishSecretRef` is the Secret created in step 1. It must be in the same namespace as the pod. The `SecretProviderClass` must also be in that namespace.

## Auth model and limitations

Auth uses a DigitalOcean personal access token stored in a Kubernetes Secret in the application namespace. The pod volume references that Secret with `nodePublishSecretRef`. Kubernetes only looks up that Secret in the pod's namespace, so each namespace that mounts secrets needs its own copy of the token Secret.

Workload identity is not supported.

| Variable | Required | Notes |
| --- | --- | --- |
| `DO_SECRETS_API_BASE_URL` | no | Default `https://api.digitalocean.com`. Optional override on the provider DaemonSet for e2e / testing. |

## Upgrade

To upgrade with helm, bump the chart version and image tag:

```sh
helm upgrade csi-secrets-store-provider-do \
  oci://ghcr.io/digitalocean-packages/csi-secrets-store-provider-do \
  --version 0.1.0 \
  -n kube-system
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

### Auth errors (`nodePublishSecretRef`, HTTP 401)

The provider reads a DigitalOcean PAT from the Secret named in the pod volume's `nodePublishSecretRef`. The Secret must exist in the pod's namespace and contain the key `doApiToken`.

```sh
kubectl -n <namespace> get secret do-secrets-manager-token
kubectl -n <namespace> get pod <workload-pod> -o yaml | grep -A2 nodePublishSecretRef
```

If secret rotation is enabled, the Secret must be labeled `secrets-store.csi.k8s.io/used=true`.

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
-. Attach `deployment/provider-do-installer.yaml` to the GitHub Release
