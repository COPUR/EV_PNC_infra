# EV_PNC_infra (Private)

Platform infrastructure-as-code for the EV_PNC platform across `dev`, `test`, `preprod`, and `prod` environments. Implements the `ADR-0020` (`P1-02`) Türkiye dual-region Managed Kubernetes baseline (`tr-istanbul-1` active + `tr-ankara-1` warm standby), `TR-17` parameter-referenced static egress and CSR bindings (see [static-egress-allowlist-onboarding.md](runbooks/static-egress-allowlist-onboarding.md)), `TR-18` HSM/Vault partition isolation, Prometheus SLO alert rules, Argo CD `ApplicationSet`, and operational runbooks.

## Owning Squad

- **Squad:** PLT Platform (`platform-squad`)
- **Kaneo board:** `PLT`
- **Shared modules:** `COPUR/EV_PNC_infra-modules`

## Repository Structure

```mermaid
flowchart LR
  Check["cmd/infra-check (Go 1.27)"] --> Envs["envs/ (dev, test, preprod, prod)"]
  Envs --> Active["tr-istanbul-1 (Active)"]
  Envs --> Standby["tr-ankara-1 (Warm Standby)"]
  Argo["argocd/platform-applicationset.yaml"] --> Envs
  Obs["observability/prometheus-slo-rules.yaml"] --> Envs
```

| Path | Purpose |
| --- | --- |
| `envs/{dev,test,preprod,prod}/` | Environment-scoped Terraform stacks (`main.tf`, `variables.tf`, `outputs.tf`, `egress-allowlist.tf`, `vault-partitions.tf`, `terraform.tfvars.example`) |
| `cmd/infra-check/` | Go CLI validator and tests enforcing environment file completeness and zero wildcard/public IPv4 literals |
| `argocd/` | Argo CD `ApplicationSet` manifest for platform services |
| `observability/` | Prometheus SLO alerting rules |
| `runbooks/` | Operational runbooks for static egress onboarding and Hub mTLS CSR rotation |

## How to Run

### Prerequisites

- Go `1.27+` (for `infra-check` validation and tests)
- Terraform `>= 1.6.0` (only when planning environment stacks against configured remote backends)

### Run the Infrastructure Validator

Run the validation CLI from the repository root to verify all four environment stacks (`dev`, `test`, `preprod`, `prod`) and IP/CIDR guardrails:

```bash
go run ./cmd/infra-check
```

Expected output:

```text
infra-check: OK (envs dev/test/preprod/prod validated)
```

For Terraform environment work, copy the environment's `terraform.tfvars.example` locally without committing `.tfvars` files or secrets (all egress allocations and secrets must stay parameter/Vault referenced).

## How to Test

Run linting (`go vet`), unit tests, and the end-to-end CLI smoke test with the race detector enabled:

```bash
go vet ./...
go test -race -v ./...
```

To run only the end-to-end smoke test:

```bash
go test -race -v -run TestEndToEndSmoke ./cmd/infra-check
```

### Continuous Integration Checks

Every pull request automatically runs:

- **Lint, tests, and smoke check** (`.github/workflows/ci.yml`): `go vet ./...`, `go test -race -v ./...`, and `go run ./cmd/infra-check`.
- **Secrets scan and repository audit** (`.github/workflows/auditor.yml`): `gitleaks` secrets scan and repository guardrail audit.
- **Automated PR review** (`.github/workflows/review.yml`): `review / verdict`.
