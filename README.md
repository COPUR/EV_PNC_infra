# EV_PNC_infra (Private)

Platform environments (`dev`, `test`, `preprod`, `prod`) implementing the `ADR-0020` (`P1-02`) Türkiye dual-region Managed Kubernetes baseline (`tr-istanbul-1` active + `tr-ankara-1` warm standby), `TR-17` parameter-referenced static egress/CSR bindings (see [static-egress-allowlist-onboarding.md](runbooks/static-egress-allowlist-onboarding.md)), `TR-18` HSM/Vault partition isolation, Prometheus SLO alerts, Argo CD `ApplicationSet`, and operational runbooks.

## Verification
```bash
go vet ./... && go test -race -v ./...
go run ./cmd/infra-check
```
