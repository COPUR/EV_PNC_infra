@PLT-53 @P6-02 @UC-PLT-35 @PLT-FS-06 @PLT-F86 @UC-PLT-BACKLOG @PLT-FS-BACKLOG @PLT-F-53
Feature: Launch SLOs, On-Call Alert Routing, and Error Budget Policy (P6-02)
  In order to protect driver experience and financial reliability at public launch
  As the PLT Platform DevOps owner
  I want verified SLOs for session start success, auth latency, and payment success with multi-window burn-rate alerts routed to on-call and an enforceable error-budget policy

  Background:
    Given the launch SLO and alerting policy at "observability/p6-02-launch-slos-alerting.json"
    And the Prometheus launch SLO recording and alerting rules at "observability/p6-02-prometheus-launch-slos.yaml"
    And the error-budget policy runbook at "runbooks/p6-02-error-budget-policy.md"
    And the workflow verification pattern "/plt/observability-baseline/evpnc-platform-infra/mvp-1/launch-slos-alerting/v01/verify-launch-slos"

  @happy @launch-slos @alert-routing
  Scenario: Launch SLOs cover start success, auth latency, and payment success and route alerts to on-call
    When "ValidatePolicy" and "ValidatePrometheusRules" evaluate the P6-02 launch observability artifacts
    Then SLOs are defined for "session_start_success", "auth_latency_p99", and "payment_success" with 30-day rolling windows
    And every fast-burn critical alert routes to the on-call paging receiver and every slow-burn ticket alert routes to the on-call ticket receiver with runbook annotations

  @happy @error-budget-policy
  Scenario: Error-budget policy enforces release freeze and remediation priority when burn exceeds thresholds
    When "EvaluateErrorBudget" evaluates remaining error budget and active fast-burn state
    Then healthy budget permits normal releases, exhausted or fast-burning budget freezes feature releases while allowing reliability/security hotfixes, and "runbooks/p6-02-error-budget-policy.md" documents the policy

  @negative @fail-closed
  Scenario: Missing required SLO, unrouted alert, invalid objective bounds, or incomplete error-budget runbook fails closed
    Given a mutated policy missing "payment_success", routing an alert to an unknown receiver, setting an invalid SLO target, or omitting error-budget freeze rules
    When P6-02 validation runs
    Then validation fails closed with an explicit error and zero partial approval

  @idempotency
  Scenario: Re-running P6-02 SLO, alert routing, and error-budget evaluations is deterministic and side-effect free
    When P6-02 validators and "EvaluateErrorBudget" run repeatedly on identical inputs
    Then every run produces identical results and mutates no files
