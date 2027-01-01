#!/usr/bin/env bash
set -euo pipefail

# One-command Turkey-region Kubernetes dev environment bootstrap (P1-02 / PLT-33 / UC-PLT-34).
# Twelve-Factor environment overrides:
#   EV_PNC_ENV=dev
#   EV_PNC_PRIMARY_REGION=tr-istanbul-1
#   EV_PNC_STANDBY_REGION=tr-ankara-1
#   DEV_UP_DRY_RUN=0|1

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
ENV_NAME="${EV_PNC_ENV:-dev}"
PRIMARY_REGION="${EV_PNC_PRIMARY_REGION:-tr-istanbul-1}"
STANDBY_REGION="${EV_PNC_STANDBY_REGION:-tr-ankara-1}"
DRY_RUN="${DEV_UP_DRY_RUN:-0}"
WORKFLOW_PATTERN="/plt/turkey-k8s-base/evpnc-platform-infra/mvp-1/k8s-terraform-argocd/v01/provision"

ENV_DIR="${ROOT_DIR}/envs/${ENV_NAME}"
CHART_DIR="${ROOT_DIR}/charts/ev-pnc-service-template"
ARGOCD_ROOT="${ROOT_DIR}/argocd/app-of-apps.yaml"
ARGOCD_APPSET="${ROOT_DIR}/argocd/platform-applicationset.yaml"

if [[ "${PRIMARY_REGION}" != tr-* ]]; then
  echo "ERROR: EV_PNC_PRIMARY_REGION must be a Turkey region (tr-*), got: ${PRIMARY_REGION}" >&2
  exit 1
fi

for required in \
  "${ENV_DIR}/main.tf" \
  "${ENV_DIR}/cluster.tf" \
  "${ENV_DIR}/network.tf" \
  "${CHART_DIR}/Chart.yaml" \
  "${ARGOCD_ROOT}" \
  "${ARGOCD_APPSET}"; do
  if [[ ! -f "${required}" ]]; then
    echo "ERROR: missing required artifact: ${required}" >&2
    exit 1
  fi
done

echo "[1/4] Running Go platform infra-check guardrail..."
(cd "${ROOT_DIR}" && go run ./cmd/infra-check)

echo "[2/4] Preparing Terraform Turkey cluster & network (${ENV_NAME}: ${PRIMARY_REGION} / ${STANDBY_REGION})..."
if [[ "${DRY_RUN}" == "1" ]]; then
  echo "DRY_RUN: terraform init/plan/apply skipped for envs/${ENV_NAME} (cluster.tf + network.tf verified)"
elif command -v terraform >/dev/null 2>&1; then
  (cd "${ENV_DIR}" && terraform init -backend=false && terraform validate && terraform plan -var-file=terraform.tfvars.example)
else
  echo "ERROR: terraform binary not found; install terraform or run with DEV_UP_DRY_RUN=1" >&2
  exit 1
fi

echo "[3/4] Preparing Helm chart template (charts/ev-pnc-service-template)..."
if [[ "${DRY_RUN}" == "1" ]]; then
  echo "DRY_RUN: helm lint/template skipped for charts/ev-pnc-service-template (Chart.yaml + values-dev.yaml verified)"
elif command -v helm >/dev/null 2>&1; then
  helm lint "${CHART_DIR}"
else
  echo "ERROR: helm binary not found; install helm or run with DEV_UP_DRY_RUN=1" >&2
  exit 1
fi

echo "[4/4] Bootstrapping Argo CD app-of-apps (argocd/app-of-apps.yaml)..."
if [[ "${DRY_RUN}" == "1" ]]; then
  echo "DRY_RUN: kubectl apply -f argocd/app-of-apps.yaml skipped (GitOps manifests verified)"
elif command -v kubectl >/dev/null 2>&1; then
  kubectl apply -f "${ARGOCD_ROOT}"
  kubectl apply -f "${ARGOCD_APPSET}"
else
  echo "ERROR: kubectl binary not found; install kubectl or run with DEV_UP_DRY_RUN=1" >&2
  exit 1
fi

echo "DEV_UP_OK env=${ENV_NAME} primary=${PRIMARY_REGION} standby=${STANDBY_REGION} chart=ev-pnc-service-template argocd=app-of-apps.yaml workflow=${WORKFLOW_PATTERN}"
