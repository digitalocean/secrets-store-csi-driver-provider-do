# secrets-store-csi-driver-provider-do

Secrets Store CSI Driver provider for DigitalOcean Secrets Manager.

## Features

- Mount secrets that are stored in DigitalOcean Secrets Manager to pods
- Supports sync with Kubernetes Secrets
- Supports automatic rotation of secrets

## Prerequisites

- Kubernetes 1.21+
- A DigitalOcean personal access token (PAT) that can read Secrets Manager secrets
- Helm

DigitalOcean Kubernetes is the primary tested platform, however the provider should work on any Kubernetes cluster that can reach `api.digitalocean.com`. It is not installed on DigitalOcean Kubernetes clusters by default.

## Install with Helm (preferred)

### 1. Create the API token Secret

The Helm chart does **not** create a DigitalOcean PAT for use. Follow [Create and store the token](#1-create-and-store-the-token) to generate the token and store it in the application namespace. Minimally you can run the following, but a production cluster should have additional configuration to secure the token:

```sh
touch token.env
vi token.env   # Add one line: doApiToken=YOUR_DO_API_TOKEN
kubectl create secret generic do-secrets-manager-token \
  --from-env-file=token.env \
  -n default
rm -f token.env
```

### 2. Install the chart

By default the chart installs the upstream Secrets Store CSI Driver.

```sh
helm install csi-secrets-store-provider-do \
  oci://ghcr.io/digitalocean-packages/csi-secrets-store-provider-do \
  --version 0.1.0 \
  -n kube-system
```

To enable automatic rotation at install time (see [Automatic rotation](#automatic-rotation)):

```sh
helm install csi-secrets-store-provider-do \
  oci://ghcr.io/digitalocean-packages/csi-secrets-store-provider-do \
  --version 0.1.0 \
  -n kube-system \
  --set secrets-store-csi-driver.enableSecretRotation=true \
  --set secrets-store-csi-driver.rotationPollInterval=2m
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

### Sync to a Kubernetes Secret

Add `secretObjects` so the CSI driver also writes a Kubernetes Secret. `objectName` must match the mounted `fileName`.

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
  secretObjects:
    - secretName: my-synced-secret
      type: Opaque
      data:
        - objectName: my-secret
          key: password
```

The synced Secret is created when a pod mounts the `SecretProviderClass`. Apps can then use `envFrom` / `secretKeyRef`.

The synced Secret is a second copy of the Secrets Manager values. Give it a different name from the API token Secret and keep `do-secrets-manager-token` out of `secretObjects`.

### Mount on a pod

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

## Automatic rotation

When enabled, the Secrets Store CSI Driver periodically re-fetches secrets and updates mounted files under the CSI volume. If the `SecretProviderClass` also defines `secretObjects`, the driver updates those synced Kubernetes Secrets as well.

Automatic Rotation does **not** restart pods. Processes that only read secrets at startup keep the old value until they reload. Use [Reloader](#restart-pods-with-reloader) if you need automatic restarts.

### 1. Enable rotation on the CSI driver

Install or upgrade the chart with rotation enabled:

```sh
helm upgrade --install csi-secrets-store-provider-do \
  oci://ghcr.io/digitalocean-packages/csi-secrets-store-provider-do \
  --version 0.1.0 \
  -n kube-system \
  --set secrets-store-csi-driver.enableSecretRotation=true \
  --set secrets-store-csi-driver.rotationPollInterval=2m
```

`rotationPollInterval` defaults to `2m` in the upstream chart; set it lower only for testing.

### 2. Sync to a Kubernetes Secret (optional)

To also keep a Kubernetes Secret in sync, add `secretObjects` to the `SecretProviderClass` as shown in [Sync to a Kubernetes Secret](#sync-to-a-kubernetes-secret).

### 3. Verify

Mount the secret as usual ([Mount on a pod](#mount-on-a-pod)). After a Secrets Manager value changes, wait for one poll interval, then confirm the mount updated:

```sh
kubectl exec -n default deploy/your-app -- cat /mnt/secrets-store/my-secret
```

If you configured sync, also confirm the Kubernetes Secret:

```sh
kubectl get secret my-synced-secret -n default -o jsonpath='{.data.password}' | base64 -d
```

### Restart pods with Reloader

If the app does not watch the mounted file or consumes the secret as environment variables from the synced Secret, install [Stakater Reloader](https://github.com/stakater/Reloader).

```sh
helm repo add stakater https://stakater.github.io/stakater-charts
helm repo update
helm install reloader stakater/reloader -n reloader --create-namespace
```

You will need to annotate the Deployment to reload when the synced Secret changes:
```sh
kubectl annotate deployment your-app -n default secret.reloader.stakater.com/reload=my-synced-secret
```

After you rotate the secret in Secrets Manager, the CSI driver updates the secret, Reloader rolls the Deployment, and the new pod mounts the new value.

## Secure the API token

The provider authenticates with a DigitalOcean personal access token. Kubernetes only looks up that Secret in the pod's namespace, so each namespace that mounts secrets needs its own copy of the token Secret.

### 1. Create and store the token

In the [DigitalOcean control panel](https://docs.digitalocean.com/reference/api/create-personal-access-token/), expand **Account**, then click **API**. On the Tokens tab, click **Generate New Token**.

1. Set **Expiration** to a date you can replace before it arrives. After that date the token will stop working, and attempts to fetch secrets will fail.
2. Select **Custom Scopes**, then select only `secret:read`.
3. Click **Generate Token** and copy the value.

`secret:read` is the narrowest token scope that can call `GET /v2/security/secrets/{secret}`.

Create one token per namespace so you can delete one namespace's token without changing the others.

Store the token in the same namespace as the workload you want to access secrets:

```sh
touch token.env
vi token.env   # Add one line: doApiToken=YOUR_DO_API_TOKEN
kubectl create secret generic do-secrets-manager-token \
  --from-env-file=token.env \
  -n <namespace>
rm -f token.env
```

Repeat this for each namespace that mounts secrets.

### 2. Reference the Secret from the pod volume

In the pod, set `nodePublishSecretRef.name` to `do-secrets-manager-token`. Do not reference that Secret from `env`, `envFrom`, a secret volume, a projected volume, or `imagePullSecrets`.

On Kubernetes 1.30 or later, you can prevent other resources from accessing it with an admission policy.

```sh
kubectl apply -f https://raw.githubusercontent.com/digitalocean/secrets-store-csi-driver-provider-do/main/examples/do-pat-admission-policy.yaml
```

If your Secret name is not `do-secrets-manager-token`, download the file, change the `tokenSecret` expression, and apply the edited file:

```yaml
- name: tokenSecret
  expression: "'do-secrets-manager-token'"
```

### 3. Limit reads of the token Secret

A user or ServiceAccount can read `doApiToken` when its Role in this namespace includes any of these verbs on `secrets`:

- `get` allows `kubectl get secret do-secrets-manager-token`.
- `list` allows `kubectl get secrets` and includes this Secret in the result.
- `watch` streams the same data.

The kubelet can read `nodePublishSecretRef` with the node's permission. An application pod can still mount the volume with none of these verbs.

A Role that omits `get`, `list`, and `watch` on `secrets` prevents that subject from reading the token. The built-in `edit` and `admin` roles include all three, so a binding to either role can access the PAT.

A Role can allow `get` on some Secrets and still block `kubectl get secret do-secrets-manager-token` by setting `resourceNames` to the other Secret names. That field applies to `get` only. The same Role still returns `doApiToken` when it also grants `list` or `watch`. Omit both verbs on that Role.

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

User-facing changes are tracked in [CHANGELOG.md](CHANGELOG.md). Update that file before you tag a release: move items from `[Unreleased]` into a new `X.Y.Z` section.

Tag `vX.Y.Z` triggers `.github/workflows/release.yaml`, which will:
- build and push the provider container to `ghcr.io/digitalocean-packages/secrets-store-csi-driver-provider-do:vX.Y.Z`
- Push the helm chart to `oci://ghcr.io/digitalocean-packages/csi-secrets-store-provider-do:X.Y.Z`
- Attach `deployment/provider-do-installer.yaml` to the GitHub Release

## License

Licensed under the Apache License, see [LICENSE](LICENSE) for details. There are third party dependencies, see [NOTICE](NOTICE) for details.
