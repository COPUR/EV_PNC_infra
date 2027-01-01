@PLT-34 @UC-PLT-35 @PLT-FS-06 @PLT-F43 @mvp-1
Feature: Platform observability baseline with OpenTelemetry, Prometheus, Grafana, and KVKK log retention
  As the PLT DevOps platform agent
  I want OpenTelemetry distributed tracing across services, Prometheus SLO rules and per-service Grafana dashboards,
  and KVKK-compliant in-country log retention policies validated by infra-check
  So that every EV_PNC service is observable in Turkey without violating KVKK privacy or residency rules.

  Background:
    Given the private platform repository is "COPUR/EV_PNC_infra"
    And the workflow pattern is "/plt/observability-baseline/evpnc-platform-infra/mvp-1/otel-prometheus-kvkk-logs/v01/verify-observability-stack"

  @happy @otel
  Scenario: OpenTelemetry collector wires W3C trace propagation and KVKK PII redaction across services
    When the platform observability check validates "observability/otel-collector-config.yaml"
    Then OTLP gRPC and HTTP receivers collect traces and metrics without wildcard "0.0.0.0" binds
    And the KVKK redaction processor strips or hashes sensitive PII attributes before export to "tr-istanbul-1"

  @happy @metrics @grafana
  Scenario: Prometheus SLO rules and per-service Grafana dashboards cover latency, error rate, and roaming flows
    When the platform observability check validates Prometheus and Grafana assets under "observability/"
    Then "observability/prometheus-slo-rules.yaml" defines P95 and P99 latency and availability SLO alerts
    And "observability/grafana/dashboards/ev-pnc-service-overview.json" and "ev-pnc-ocpi-hub.json" parse as valid dashboards with per-service filters

  @happy @kvkk
  Scenario: Log retention policy enforces KVKK TTL tiers, in-country Turkey residency, and automatic erasure
    When the platform observability check validates "observability/kvkk-log-retention-policy.yaml"
    Then application logs retain for "90d", security audit logs for "730d", and statutory consent/billing logs for "3650d"
    And cross-border log export and indefinite retention are explicitly disabled

  @negative @fail-closed
  Scenario: Observability check fails closed on missing artifacts, invalid Grafana JSON, wildcard binds, or KVKK policy violations
    Given a candidate observability tree with missing OTel config, broken dashboard JSON, "0.0.0.0" bind, or "cross_border_log_export_allowed: true"
    When "validateObservabilityBaseline" runs
    Then it fails closed and reports every violation explicitly
