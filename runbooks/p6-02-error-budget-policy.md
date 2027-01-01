# Launch SLOs, On-Call Alert Routing & Error Budget Policy (`P6-02` / `PLT-53`)

- **Card**: `PLT-53` (`P6-02`)
- **Use Case**: `UC-PLT-35` (Platform Observability Baseline with KVKK-Compliant Retention)
- **Feature**: `PLT-F86` (`features/plt/86_launch_slos_and_alerting.feature`)
- **Workflow ID**: `/plt/observability-baseline/evpnc-platform-infra/mvp-1/launch-slos-alerting/v01/verify-launch-slos`
- **Owner**: DevOps agent (`PLT Platform` squad)

---

## 1. Launch Service Level Objectives (30-Day Rolling Window)

| SLO ID | Service | SLI Definition | Objective | 30-Day Error Budget |
|---|---|---|---:|---:|
| `session_start_success` | `ocpi-emsp` | Accepted charging session starts / valid start requests | **99.0%** | 1.0% |
| `auth_latency_p99` | `hub-gateway` | Token / Plug&Charge auth requests completing in `<= 150 ms` | **99.5%** | 0.5% |
| `payment_success` | `payments-service` | Successful PSP pre-authorizations & captures / valid attempts | **99.5%** | 0.5% |

---

## 2. Multi-Window Burn-Rate Alert Routing to On-Call

- **Fast Burn (`14.4x` over `5m` + `1h`, `severity: critical`)**: Consumes ~2% of the 30-day budget per hour. Routes immediately to **`oncall-pager`** (pages on-call duty engineer and opens incident bridge).
- **Slow Burn (`3.0x` over `1h` + `6h`, `severity: warning`)**: Consumes ~10% of the 30-day budget in 24 hours. Routes to **`oncall-ticket`** (high-priority triage queue reviewed within business/shift SLA).
- Every alert carries `slo_id`, `receiver`, and a clickable `runbook` annotation (`runbooks/pilot-prod-oncall.md` or this document).
- All telemetry and logs respect `TR-18` secret redaction and KVKK data minimization.

---

## 3. Error Budget Policy & Release Freeze Rules

1. **Green Zone (`> 25%` budget remaining, no active fast-burn)**: Feature releases proceed through normal CI, `ci-approver`, and staged rollout (`scale-testing-strategy` Layer 3).
2. **Yellow Zone (`<= 25%` budget remaining)**: Mandatory reliability review on every PR touching `ocpi-emsp`, `hub-gateway`, or `payments-service`; prioritize top latency/error contributors in the sprint backlog.
3. **Red Zone (`0%` budget remaining OR active `14.4x` fast-burn critical alert)**:
   - **Automatic Feature Freeze (`freeze_feature_releases`)**: Non-essential feature deployments to `prod` are paused.
   - **Allowed Exceptions**: Only reliability fixes restoring the breached SLO, security patches, and rollbacks are permitted (still passing full CI gates and human Gate A release approval).
   - **Unfreeze Criteria**: Root-cause blameless postmortem action items carded on the squad board, active fast-burn resolved, and 30-day rolling SLO back inside budget (or explicit Product Owner + DevOps exception recorded on the `DEC` board).
