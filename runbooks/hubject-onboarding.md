# Runbook: Hubject Onboarding (`H-09`, `T-HUBJECT-21`, `TR-17`, `TR-18`)

- **Card**: `PLT-44` (`H-09`)
- **Use Case**: `UC-PLT-40` (Roaming Hub Static Egress IPs, Allow-Lists, and mTLS Certificates)
- **Feature**: `PLT-F77` (`features/plt/77_hubject_onboarding_runbook.feature`)
- **Workflow ID**: `/plt/hub-egress-mtls/evpnc-platform-infra/mvp-1/hubject-onboarding-runbook/v01/verify-onboarding-runbook`
- **Owner**: DevOps agent (`PLT Platform` squad)
- **Prerequisites**: `TR-13` (legal/KVKK cross-border readiness), `TR-17` (`runbooks/static-egress-allowlist-onboarding.md`), `TR-18` (`runbooks/hub-mtls-csr-rotation.md`)

---

## 1. HSM-Backed mTLS CSRs (`TR-18`)

All Hubject OICP 2.3 and OPCP 1.0 mutual-TLS private keys are generated inside environment-scoped HSM partitions (`envs/<env>/vault-partitions.tf`) and are strictly non-exportable.

| Environment | HSM Partition URI | Hubject Target | CSR Common Name Pattern |
|---|---|---|---|
| `dev` | `vault://hsm-tr/partitions/ev-pnc-dev-hub-mtls` | Local Simulator (`EV_PNC_simulator`) | `CN=emp-dev.ev-pnc.internal` |
| `test` | `vault://hsm-tr/partitions/ev-pnc-test-hub-mtls` | Hubject QA | `CN=emp-test.ev-pnc.internal` |
| `preprod` | `vault://hsm-tr/partitions/ev-pnc-preprod-hub-mtls` | Hubject QA (DR rehearsal) | `CN=emp-preprod.ev-pnc.internal` |
| `prod` | `vault://hsm-tr/partitions/ev-pnc-prod-hub-mtls` | Hubject PROD | `CN=emp-prod.ev-pnc.internal` |

### CSR Generation & Rotation Procedure
1. Generate an ECDSA P-256 (or RSA-3072 if required by Hubject CA profile) key pair directly inside the target `hub_mtls` HSM partition. Never export private key material to disk, CI logs, or Git.
2. Produce the PKCS#10 CSR with `SAN` matching the environment's registered egress identity and submit the CSR via the Hubject Partner Portal (`QA` first, then `PROD`).
3. Verify the signed certificate chain (leaf + intermediate + Hubject root) and store the public certificate alongside the HSM key handle.
4. Rotate certificates at **T-30 days** before expiry using dual-slot overlap in `hub_mtls` (`runbooks/hub-mtls-csr-rotation.md`). Keep `hubject-qa` and `hubject-prod` keys strictly separate.

---

## 2. Static Egress IPs & Allow-Lists (`TR-17`)

Hubject enforces IP allow-listing for outbound eMSP API calls and inbound callback delivery. Never commit real public IPv4 literals to Git; resolve allocation IDs from parameter store at deployment time.

| Environment | Regions | Parameter Reference | Allow-List Scope |
|---|---|---|---|
| `dev` | `tr-istanbul-1` | `/ev-pnc/dev/network/nat-egress-allocation-id` | Simulator only (no external hub egress) |
| `test` | `tr-istanbul-1` | `/ev-pnc/test/network/nat-egress-allocation-id` | Hubject QA allow-list |
| `preprod` | `tr-istanbul-1` + `tr-ankara-1` | `/ev-pnc/preprod/network/nat-egress-allocation-id` | Hubject QA + DR failover rehearsal |
| `prod` | `tr-istanbul-1` (primary) + `tr-ankara-1` (warm standby) | `/ev-pnc/prod/network/nat-egress-allocation-id` | Hubject PROD dual-region allow-list |

### Submission & Verification Steps
1. Allocate static NAT egress EIPs in both `tr-istanbul-1` and `tr-ankara-1` and record their allocation IDs under `/ev-pnc/<env>/network/nat-egress-allocation-id`.
2. Submit the resolved static egress CIDR `/32` entries (primary + standby) in the Hubject portal IP allow-list screen at least 5 business days before cutover.
3. Verify mutual TLS handshake and OICP `eRoamingPullEVSEStatus` from both regions before marking allow-list propagation complete.

---

## 3. Hubject Portal Flags

Configure the following flags consistently in Hubject QA and PROD portals before enabling traffic:

- **Role**: `EMP` (e-Mobility Provider) — OICP `2.3` enabled, OPCP `1.0` (Plug&Charge MO) enabled where contractually active.
- **Authorization Mode**: `AuthorizeRemoteStart` / `AuthorizeRemoteStop` enabled; `AuthorizeStart` / `AuthorizeStop` online callback URLs registered with mTLS enforced.
- **CDR Delivery**: `eRoamingChargeDetailRecord` push endpoint enabled plus `eRoamingGetChargeDetailRecords` pull enabled for reconciliation.
- **Pricing & Static Data**: `PullEVSEData` (`v2.3`), `PullEVSEStatus` (`v2.1`), `PullPricingProductData` (`v1.0`), and `PullEVSEPricing` (`v1.0`) enabled.
- **Webhook Subscriptions (OPCP)**: Register signed webhook endpoint (`/v1/webhook/endpoints`) for certificate lifecycle events (`root.cert.added`, `mo.prov.cert.*`) and verify `X-Hubject-Signature` HMAC-SHA256 validation.
- **Signature Header Handling**: Verify `X-Hubject-Signature` (and fallback aliases `X-Operator-Signature` / `payload-signature` per pinned contract findings).

---

## 4. Provider ID Setup

- **Format**: ISO 15118 / OICP 2.3 eMSP Provider ID (`<CC>-<PID>` or `<CC>*<PID>`, where `<CC>` is 2-letter uppercase ISO 3166-1 alpha-2 country code e.g. `TR` and `<PID>` is 3-character uppercase alphanumeric party ID e.g. `TR-TST` in QA/simulator, production ID assigned by eMI3/Hubject).
- **Twelve-Factor Configuration**: Inject `HUBJECT_PROVIDER_ID` via environment configuration (`envs/<env>/`); never hardcode production Provider IDs in application code.
- **Consistency Check**: Confirm the exact Provider ID matches across:
  1. Hubject Partner Portal EMP profile,
  2. OICP path parameter `{providerID}` and request body `ProviderID`,
  3. eMAID contract IDs (`<CC>-<PID>-C<8 chars>-<check>`), and
  4. mTLS client certificate organizational attributes.

---

## 5. Acceptable Use Policy (AUP) Rate Limits

Hubject enforces per-minute Acceptable Use Policy (AUP) limits per OICP service. Exceeding AUP thresholds returns HTTP `429 Too Many Requests` with `Retry-After`. Configure token-bucket egress rate limiters in `hub-gateway` below the portal AUP ceiling:

| OICP Operation | AUP Service Name | Guardrail Behavior |
|---|---|---|
| `evse-data-pull` | `PullEVSEData` | Delta sync preferred (`LastCall`), honor `Retry-After`, page size <= 2000 |
| `evse-status-pull` | `PullEVSEStatus` | Scheduled poll interval aligned with profile AUP per-minute budget |
| `remote-start` | `AuthorizeRemoteStart` | Interactive driver traffic; circuit-break on sustained `429`/`5xx` |
| `remote-stop` | `AuthorizeRemoteStop` | Interactive driver traffic; idempotent retry with exponential backoff |
| `cdr-pull` | `GetChargeDetailRecords` | Bounded time-window reconciliation; never full-history scan |
| `evse-pricing-pull` | `PullEVSEPricing` | Batch pull on tariff change schedule |
| `pricing-products-pull` | `PullPricingProductData` | Batch pull on product catalogue refresh |
| `charging-notifications` | `ChargingNotifications` | Inbound eMSP webhook receiver; fast 200 ACK with async processing |

---

## 6. Operational Rules, Cutover, and Incident Response

1. **Pre-Cutover Smoke (`T-HUBJECT-21`)**: Execute `EV_PNC_simulator` contract suite (`T-HUBJECT-03`, `T-HUBJECT-33`), then run Hubject QA live smoke (`PullEVSEStatus`, `AuthorizeRemoteStart`, `AuthorizeRemoteStop`, `GetChargeDetailRecords`).
2. **Dual-Region Failover**: Validate egress from `tr-ankara-1` warm standby prior to PROD go-live so Hubject allow-list includes both regions without manual ticket delay during failover.
3. **Log Redaction (`TR-18`)**: Ensure `Authorization`, `X-Hubject-Signature`, `X-Operator-Signature`, `payload-signature`, OAuth tokens, and private keys are redacted (`[REDACTED]`) before log shipping.
4. **Incident Escalation & Rollback**:
   - On `401`/`403`/TLS handshake failure: verify certificate expiry, HSM handle binding, and active NAT egress IP against Hubject allow-list.
   - On `429` AUP breach: throttle background `PullEVSEData`/`PullEVSEStatus` sync workers immediately while preserving interactive `AuthorizeRemoteStart`/`AuthorizeRemoteStop` quota.
   - On Hubject outage (`5xx` / timeout > 10s): trip `hub-gateway` circuit breaker, surface degraded status to drivers, and queue CDR reconciliation for post-recovery replay.
5. **Change Control**: Production portal flag, Provider ID, or certificate cutovers require owner Gate A approval; no automated agent performs production deployment or restart.

---

## 7. DevOps Agent Review & Sign-Off (`H-09`)

- **Reviewer Role**: DevOps agent (`PLT Platform` squad)
- **Review Status: APPROVED (DevOps agent)**
- **Checklist Verified**:
  - [x] HSM-backed mTLS CSR generation and 30-day dual-slot rotation documented (`TR-18`)
  - [x] Static NAT egress IPs parameterized via `/ev-pnc/<env>/network/nat-egress-allocation-id` across `tr-istanbul-1` and `tr-ankara-1` with zero hardcoded public IPv4 literals (`TR-17`)
  - [x] Hubject QA & PROD portal flags (OICP 2.3 EMP, OPCP 1.0 MO, webhooks, signatures) documented
  - [x] Provider ID format and Twelve-Factor environment injection rules documented
  - [x] AUP per-minute rate limits and backoff rules documented for all 8 OICP AUP services
  - [x] Operational cutover, failover, log redaction, and incident escalation rules documented
  - [x] CI verification gate `T-HUBJECT-21` (`internal/onboarding`) green
