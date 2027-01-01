# EV_PNC_infra (Private)

Platform environments (`dev`, `test`, `preprod`, `prod`) implementing the `ADR-0020` (`P1-02` / `PLT-33` / `UC-PLT-34`) Türkiye dual-region Managed Kubernetes baseline (`tr-istanbul-1` active + `tr-ankara-1` warm standby), private RFC1918 VPC/subnet networks (`envs/*/network.tf` + `envs/*/cluster.tf`), `TR-17` parameter-referenced static egress/CSR bindings (see [static-egress-allowlist-onboarding.md](runbooks/static-egress-allowlist-onboarding.md)), `TR-18` HSM/Vault partition isolation, Prometheus SLO alerts, reusable Helm chart template (`charts/ev-pnc-service-template` consuming `ev-pnc-common` from `COPUR/EV_PNC_infra-modules`), Argo CD `app-of-apps` + `ApplicationSet`, and operational runbooks.

## One-Command Dev Environment Bootstrap
```bash
# Dry-run verification (no cloud credentials required)
make dev-up-dry-run

# Full dev environment bootstrap (requires terraform, helm, kubectl)
make dev-up
```

## Verification
```bash
go vet ./... && go test -race -v ./...
go run ./cmd/infra-check
```
