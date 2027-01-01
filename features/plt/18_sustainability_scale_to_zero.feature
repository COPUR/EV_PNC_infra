@PLT-6 @X-11 @UC-PLT-16 @PLT-FS-06 @PLT-F18 @UC-PLT-BACKLOG @PLT-FS-BACKLOG @PLT-F-6
Feature: Sustainability Proxy Metrics and Non-Production Scale-to-Zero (X-11)
  In order to minimize compute and storage waste per charging session and align provider selection with AWS WAF SUS01-BP01
  As the PLT Platform DevOps owner
  I want per-service sustainability proxy metrics (CPU-seconds and GB stored per 1,000 sessions), an automated preproduction idle-to-zero schedule outside test windows, and mandatory provider energy data criteria at provider selection

  Background:
    Given the sustainability dashboard and scale-to-zero policy at "observability/x-11-sustainability-scale-to-zero.json"
    And the Prometheus sustainability proxy recording rules at "observability/x-11-prometheus-sustainability-rules.yaml"
    And the provider energy data selection runbook (SUS01-BP01) at "runbooks/x-11-sustainability-provider-selection.md"
    And the workflow verification pattern "/plt/sustainability-metrics/evpnc-platform-infra/mvp-1/nonprod-scale-to-zero/v01/scale-nonprod-to-zero"

  @happy @dashboard @proxy-metrics
  Scenario: Per-service dashboard and Prometheus rules expose CPU-seconds and GB stored per 1,000 sessions
    When "ValidatePolicy" and "ValidatePrometheusRules" evaluate the X-11 sustainability observability artifacts
    Then per-service panels and budgets are defined for "cpu_seconds_per_1k_sessions" and "gb_stored_per_1k_sessions" across core EV PnC services
    And "ComputeProxyMetrics" accurately normalizes CPU-seconds and stored GB per 1,000 charging sessions

  @happy @scale-to-zero @sus01-bp01
  Scenario: Non-production environments scale to zero outside test windows while production stays active and SUS01-BP01 energy disclosures are required
    When "EvaluateReplicaTarget" evaluates "preprod" inside and outside configured test windows and "prod" outside test windows
    Then "preprod" scales to 0 replicas outside test windows (unless an active test override is present), restores active replicas during test windows, and "prod" never scales to zero
    And "ValidateProviderSelectionRunbook" confirms SUS01-BP01 provider energy data criteria (PUE, renewable energy share, grid carbon intensity gCO2e/kWh, and Scope 2/3 reporting)

  @negative @fail-closed
  Scenario: Missing per-service proxy metric panel, non-zero idle replicas in preproduction, negative session counts, or missing SUS01-BP01 criteria fails closed
    Given a mutated policy missing a service panel, keeping preprod idle replicas above 0, passing zero or negative sessions to "ComputeProxyMetrics", or omitting SUS01-BP01 energy requirements
    When X-11 validation runs
    Then validation fails closed with an explicit error and zero partial approval

  @idempotency
  Scenario: Re-running X-11 sustainability validations, proxy metric calculations, and scale-to-zero evaluations is deterministic and side-effect free
    When X-11 validators, "ComputeProxyMetrics", and "EvaluateReplicaTarget" run repeatedly on identical inputs
    Then every run produces identical results and mutates no files
