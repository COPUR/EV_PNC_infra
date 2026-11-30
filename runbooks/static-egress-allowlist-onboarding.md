# Runbook: Türkiye Dual-Region Hosting & Hub Static Egress Onboarding (`P1-02`, `TR-17`)

- **Governance Baseline (`P1-02`):** Accepted (`2026-11-30`) — **Türkiye Dual-Region Managed Kubernetes** (`tr-istanbul-1` active primary + `tr-ankara-1` warm standby, Strimzi Kafka 4.x KRaft + MirrorMaker 2, `RPO <= 5 min`, `RTO <= 1 h`).
- **Security Invariant:** Never commit public IPv4/CIDR literals or `0.0.0.0/0` into Terraform or runbooks (`tools/validate_platform_infra.py` enforces this in CI). Always reference parameter/secret store paths.

---

## 1. Environment Parameter Store References (`TR-17`)

Each environment stack (`envs/{dev,test,preprod,prod}/egress-allowlist.tf`) resolves static NAT gateway egress allocations exclusively via parameter references:

| Environment | Türkiye Region Role | NAT Egress Parameter Reference | Hubject Target Environment |
|---|---|---|---|
| `dev` | `tr-istanbul-1` (sandbox) | `/ev-pnc/dev/network/nat-egress-allocation-id` | Simulator only (`EV_PNC_simulator`) |
| `test` | `tr-istanbul-1` (integration) | `/ev-pnc/test/network/nat-egress-allocation-id` | Hubject QA (integration testing) |
| `preprod` | `tr-istanbul-1` + `tr-ankara-1` (DR rehearsal) | `/ev-pnc/preprod/network/nat-egress-allocation-id` | Hubject QA + GIREVE Preprod + ECHX Test |
| `prod` | `tr-istanbul-1` (primary) + `tr-ankara-1` (warm standby) | `/ev-pnc/prod/network/nat-egress-allocation-id` | Hubject PROD + GIREVE PROD + ECHX PROD |

---

## 2. Operator Portal Submission Checklist (`TR-17` & `TR-18`)

1. Provision the managed NAT gateway static EIPs in `tr-istanbul-1` and `tr-ankara-1` and write their allocation IDs to `/ev-pnc/<env>/network/nat-egress-allocation-id`.
2. Generate per-hub mTLS CSRs inside the isolated `hub_mtls` KMS/HSM partitions (`envs/<env>/vault-partitions.tf`; see `runbooks/hub-mtls-csr-rotation.md`) so `hubject-qa` and `hubject-prod` never share private key material (`TR-18`).
3. Submit the `preprod`/`test` outbound NAT allocation IPs and `hubject-qa` CSR in the Hubject QA partner portal and verify mutual TLS handshake + OICP `eRoamingAuthorizeRemoteStart` smoke test.
4. Once `TR-05` external DPO / KVKK Board SCC docket numbers are registered, submit the `prod` (`tr-istanbul-1` primary + `tr-ankara-1` standby) outbound NAT allocation IPs and `hubject-prod` CSR in the Hubject PROD portal.
