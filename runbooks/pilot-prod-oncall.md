# On-Call Runbook: Pilot Production Environment (`P4-02` / `PLT-46`)

- **Card**: `PLT-46` (`P4-02`)
- **Use Case**: `UC-PLT-57` (Pilot Production Environment and On-Call Runbook)
- **Feature**: `PLT-F79` (`features/plt/79_pilot_prod_env_runbook.feature`)
- **Workflow ID**: `/plt/pilot-prod-environment/evpnc-platform-infra/mvp-1/prod-cluster-oncall-runbook/v01/provision-pilot-prod`
- **Owner**: DevOps agent (`PLT Platform` squad)

---

## 1. Separate Pilot Production Cluster & Secret Isolation

The corridor pilot runs in a dedicated production cluster (`ev-pnc-prod-tr-ist`, warm standby `ev-pnc-prod-tr-ank`, namespace `ev-pnc-prod`, VPC CIDR `10.40.0.0/16`) strictly separated from `dev`, `test`, and `preprod`.

- **Secrets Boundary**: All production secrets reside exclusively in `vault://hsm-tr/partitions/ev-pnc-prod-*` (`hub_mtls`, `oauth_oidc`, `psp_secret`, and isolated `consent`). Non-production workloads have zero IAM/Vault policy access to production partitions.
- **Data Services**: Dedicated `ev-pnc-pg-prod` (PostgreSQL HA with cross-region standby in `tr-ankara-1`), `ev-pnc-valkey-prod`, and `ev-pnc-edge-gw-prod`.
- **Change Control**: Production deployments, secret rotations, and failover cutovers require explicit owner Gate A approval.

---

## 2. Failed Charging Starts Triage & Recovery

When drivers report a failed charging start or Prometheus alerts fire (`start_success_rate < 98%` or `evpnc.kafka.dlt.published.total` spike):

1. **Correlate Request**: Capture `X-Correlation-ID` / `X-Request-ID` from the mobile app or API gateway logs (all tokens/secrets redacted per `TR-18`).
2. **Classify Failure Layer**:
   - **ISO 15118 Plug&Charge Handshake**: Check `FailureClass` (`certificate_expired_or_revoked`, `pool_not_reachable`, `evse_software`, `authorization_rejected`). Confirm the app offered immediate fallback (`app_start` / `guest_start`).
   - **Hubject OICP 2.3**: Inspect `StatusCode.Code` (`601` reserved, `602` busy, `603` unknown EVSE, `604` incompatible, `700` out of service, `429` AUP rate limit). On `429`, throttle background `PullEVSEData` sync workers first to protect interactive `AuthorizeRemoteStart`.
   - **GIREVE OCPI 2.2.1**: Inspect OCPI envelope `status_code` (`2001` invalid params, `2003` unknown location, `2004` unknown token) and async `CommandResult` (`REJECTED`, `TIMEOUT`, `FAILED`).
3. **Kafka Outbox & DLT Inspection**: Check `<topic>.<consumer-group>.dlt` for `x-dlt-reason` headers. Never blindly replay poison messages before fixing schema/contract root cause; replay only idempotent events guarded by `UNIQUE (consumer_name, event_id)`.
4. **Driver Mitigation**: Guide driver to alternative corridor EVSE or remote app start; log incident ticket with correlation ID and hub error code.

---

## 3. Payment Failures Triage & Recovery

When payment pre-authorization, capture, or settlement alerts fire:

1. **Verify Ledger & Idempotency State**: Query `payment_ledger` by `session_id` and `idempotency_key` (read-only first). Never trigger a second charge without confirming prior PSP transaction state.
2. **Classify PSP Failure**:
   - **Pre-authorization decline / 3DS timeout**: Session must not start; confirm no pending hold remains and inform driver to retry with another payment method.
   - **Capture failure after completed charging session**: Do **not** block CDR persistence. Mark ledger entry `CAPTURE_PENDING_RETRY`, let the bounded exponential-backoff retry worker run, and route exhausted retries to the payments DLT with `x-dlt-reason`.
   - **PSP 5xx / timeout**: Confirm circuit breaker state; queue reconciliation batch once PSP health recovers.
3. **Double-Charge & Refund Guardrail**: Any manual refund or ledger adjustment requires finance/owner approval and must reference the immutable `CDR` ID and WORM audit record.

---

## 4. Backup & Restore Verification Drill

Production databases (`ev-pnc-pg-prod`) and WORM audit archives enforce **RPO <= 15 minutes**, **RTO <= 60 minutes**, continuous WAL archiving, PITR, KMS/HSM encryption, and **>= 13-month Object Lock WORM retention**.

1. **Automated CI Drill (`internal/pilotprod`)**: `RunBackupRestoreDrill` executes a deterministic snapshot archive, SHA-256 manifest generation, clean-room restore, and 100% parity verification on every CI run.
2. **Scheduled Pre-Pilot & Monthly Live Restore Drill**:
   - Restore the latest encrypted PostgreSQL PITR snapshot into an isolated scratch recovery namespace (never over `ev-pnc-prod`).
   - Run row-count and SHA-256 integrity checks across `charging_sessions`, `payment_ledger`, and `consent_grants`.
   - Measure elapsed recovery time against the 60-minute RTO SLA and record evidence on the operations board.
   - Destroy the temporary recovery instance immediately after verification.

---

## 5. Escalation & Rollback Rules

- **Severity 1 (Corridor-wide start or payment outage)**: Page on-call DevOps engineer and notify PLT Platform + PAY/ROA squad leads immediately.
- **Rollback**: Revert to the last known-good Argo CD revision via Git PR (never mutate cluster resources ad-hoc via `kubectl edit`).
- **Regional Failover**: If `tr-istanbul-1` suffers sustained outage, execute dual-region failover to `tr-ankara-1` warm standby (pre-allow-listed on Hubject/GIREVE per `TR-17`) only after owner Gate A sign-off.
