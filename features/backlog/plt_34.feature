@PLT-34 @UC-PLT-BACKLOG @PLT-FS-BACKLOG @PLT-F-34 @UC-PLT-35 @PLT-FS-06 @PLT-F43
Feature: P1-03 Observability baseline (PLT-34 backlog traceability)
  As the PLT Platform squad
  I want P1-03 (PLT-34) verified against UC-PLT-35, PLT-FS-06, and PLT-F43
  So that OpenTelemetry traces, Prometheus/Grafana per-service dashboards, and KVKK log retention
  are checked automatically on every pull request in EV_PNC_infra.

  Scenario: P1-03 acceptance criteria pass infra-check deterministically
    Given workflow pattern "/plt/observability-baseline/evpnc-platform-infra/mvp-1/otel-prometheus-kvkk-logs/v01/verify-observability-stack" is registered
    When "go run ./cmd/infra-check" runs against the repository
    Then OpenTelemetry collector config, Prometheus scrape and SLO rules, Grafana dashboards, and KVKK log retention policy all pass validation
