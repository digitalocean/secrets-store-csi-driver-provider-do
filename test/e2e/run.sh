#!/usr/bin/env bash
# kind e2e: install driver + provider and mount a real Secrets Manager secret.
#
# Required env:
#   DO_API_TOKEN          DigitalOcean PAT that can read Secrets Manager
#   E2E_SM_SECRET_NAME    Secrets Manager secret name to mount
#
# Optional env:
#   E2E_SM_REGION         default: nyc3
#   E2E_SM_KEY            values-map key to mount; default: password
#   DO_SECRETS_API_BASE_URL  default: https://api.digitalocean.com

set -euo pipefail

if [[ $- == *x* ]]; then
  echo "error: refuse to run with xtrace (set -x)" >&2
  exit 1
fi
set +x

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "${ROOT}"

CLUSTER_NAME="${CLUSTER_NAME:-provider-do-e2e}"
IMAGE_VERSION="${IMAGE_VERSION:-v0.1.0-e2e}"
IMAGE_TAG="${IMAGE_TAG:-secrets-store-csi-driver-provider-do:${IMAGE_VERSION}}"
NAMESPACE="${NAMESPACE:-kube-system}"
E2E_NS="${E2E_NS:-default}"
TOKEN_SECRET_NAME="${TOKEN_SECRET_NAME:-do-secrets-manager-token}"
E2E_SM_REGION="${E2E_SM_REGION:-nyc3}"
E2E_SM_KEY="${E2E_SM_KEY:-password}"
DO_SECRETS_API_BASE_URL="${DO_SECRETS_API_BASE_URL:-https://api.digitalocean.com}"
MOUNT_FILE="${MOUNT_FILE:-e2e-secret}"

need() {
  command -v "$1" >/dev/null 2>&1 || {
    echo "error: required command not found: $1" >&2
    exit 1
  }
}

need kind
need kubectl
need helm
need docker
need curl
need jq

if [[ -z "${DO_API_TOKEN:-}" ]]; then
  echo "error: DO_API_TOKEN is required" >&2
  exit 1
fi
if [[ -z "${E2E_SM_SECRET_NAME:-}" ]]; then
  echo "error: E2E_SM_SECRET_NAME is required" >&2
  exit 1
fi

cleanup_sensitive() {
  unset DO_API_TOKEN EXPECTED_VALUE GOT API_RESP 2>/dev/null || true
  if [[ -n "${TOKEN_FILE:-}" && -f "${TOKEN_FILE}" ]]; then
    rm -f "${TOKEN_FILE}"
  fi
}
trap cleanup_sensitive EXIT

echo "==> fetching expected secret value from Secrets Manager (ground truth)"
API_RESP="$(curl -fsS \
  -H "Authorization: Bearer ${DO_API_TOKEN}" \
  -H "Content-Type: application/json" \
  "${DO_SECRETS_API_BASE_URL%/}/v2/security/secrets/${E2E_SM_SECRET_NAME}?region=${E2E_SM_REGION}")"
EXPECTED_VALUE="$(jq -r --arg k "${E2E_SM_KEY}" '.values[$k] // empty' <<<"${API_RESP}")"
unset API_RESP
if [[ -z "${EXPECTED_VALUE}" || "${EXPECTED_VALUE}" == "null" ]]; then
  echo "error: Secrets Manager response missing values[${E2E_SM_KEY}] for secret ${E2E_SM_SECRET_NAME@Q} region ${E2E_SM_REGION@Q}" >&2
  exit 1
fi

if ! kind get clusters 2>/dev/null | grep -qx "${CLUSTER_NAME}"; then
  echo "==> creating kind cluster ${CLUSTER_NAME}"
  kind create cluster --name "${CLUSTER_NAME}" --wait 120s
else
  echo "==> using existing kind cluster ${CLUSTER_NAME}"
  kind export kubeconfig --name "${CLUSTER_NAME}" >/dev/null
fi

NODE_ARCH="$(kubectl get nodes -o jsonpath='{.items[0].status.nodeInfo.architecture}')"
echo "==> building provider image ${IMAGE_TAG} (GOARCH=${NODE_ARCH})"
make compile IMAGE_VERSION="${IMAGE_VERSION}" GOARCH="${NODE_ARCH}"
docker build --load --platform "linux/${NODE_ARCH}" -t "${IMAGE_TAG}" .

echo "==> loading image into kind"
kind load docker-image "${IMAGE_TAG}" --name "${CLUSTER_NAME}"

echo "==> installing chart (driver + provider)"
make helm-deps
helm_args=(
  upgrade --install csi-secrets-store-provider-do charts/csi-secrets-store-provider-do
  --namespace "${NAMESPACE}"
  --create-namespace
  --set "image.repository=${IMAGE_TAG%%:*}"
  --set "image.tag=${IMAGE_VERSION}"
  --set image.pullPolicy=IfNotPresent
  --set secrets-store-csi-driver.install=true
  --wait --timeout 5m
)
# Only override API base URL when pointing at a non-default origin (e.g. staging).
if [[ "${DO_SECRETS_API_BASE_URL}" != "https://api.digitalocean.com" ]]; then
  helm_args+=(--set "provider.apiBaseURL=${DO_SECRETS_API_BASE_URL}")
fi
helm "${helm_args[@]}"

echo "==> waiting for provider DaemonSet"
kubectl -n "${NAMESPACE}" rollout status "daemonset/csi-secrets-store-provider-do" --timeout=180s

echo "==> creating DO API token secret in app namespace ${E2E_NS}"
TOKEN_FILE="$(mktemp)"
chmod 600 "${TOKEN_FILE}"
# Write via printf to avoid putting the token on kubectl's argv.
printf '%s' "${DO_API_TOKEN}" >"${TOKEN_FILE}"
kubectl -n "${E2E_NS}" create secret generic "${TOKEN_SECRET_NAME}" \
  --from-file=doApiToken="${TOKEN_FILE}" \
  --dry-run=client -o yaml | kubectl apply -f -
kubectl -n "${E2E_NS}" label secret "${TOKEN_SECRET_NAME}" \
  secrets-store.csi.k8s.io/used=true --overwrite
rm -f "${TOKEN_FILE}"
unset TOKEN_FILE
# PAT no longer needed after the Kubernetes Secret exists.
unset DO_API_TOKEN

echo "==> applying SecretProviderClass and test pod"
kubectl apply -n "${E2E_NS}" -f - <<EOF
apiVersion: secrets-store.csi.x-k8s.io/v1
kind: SecretProviderClass
metadata:
  name: do-sm-e2e
spec:
  provider: do-secrets-manager
  parameters:
    secrets: |
      - secretName: ${E2E_SM_SECRET_NAME}
        region: ${E2E_SM_REGION}
        fileName: ${MOUNT_FILE}
        key: ${E2E_SM_KEY}
EOF
kubectl delete pod -n "${E2E_NS}" secrets-store-e2e --ignore-not-found
kubectl apply -n "${E2E_NS}" -f "${ROOT}/test/e2e/test-pod.yaml"

echo "==> waiting for test pod"
kubectl -n "${E2E_NS}" wait --for=condition=Ready pod/secrets-store-e2e --timeout=180s

echo "==> asserting mounted secret content"
GOT="$(kubectl -n "${E2E_NS}" exec secrets-store-e2e -- cat "/mnt/secrets-store/${MOUNT_FILE}")"
if [[ "${GOT}" != "${EXPECTED_VALUE}" ]]; then
  echo "error: mounted secret does not match Secrets Manager value (lengths: got=${#GOT} want=${#EXPECTED_VALUE})" >&2
  echo "hint: kubectl -n ${NAMESPACE} logs -l app=csi-secrets-store-provider-do" >&2
  echo "hint: kubectl -n ${E2E_NS} describe pod secrets-store-e2e" >&2
  unset GOT EXPECTED_VALUE
  exit 1
fi
unset GOT EXPECTED_VALUE

echo "==> e2e passed"
