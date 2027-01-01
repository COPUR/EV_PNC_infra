@PLT-5 @X-10 @UC-PLT-15 @PLT-FS-06 @PLT-F17 @UC-PLT-BACKLOG @PLT-FS-BACKLOG @PLT-F-5
Feature: Baseline Platform Load Testing, Sizing, and Virtual-Thread Pinning Check (X-10)
  In order to replace sizing estimates in 02-tech-stack.md section 6 with measured numbers and verify JVM virtual-thread safety and telemetry runtime selection
  As the PLT Platform QA owner
  I want a reproducible median-of-three P99 baseline load harness (one lever per run from defaults), a Kafka and JDBC virtual-thread pinning check, and a data-backed telemetry runtime decision

  Background:
    Given the measured baseline sizing artifact at "benchmarks/x10-baseline-load-sizing.json"
    And the sizing report at "runbooks/x10-baseline-load-sizing-report.md"
    And the workflow verification pattern "/plt/baseline-load-sizing/evpnc-platform-infra/mvp-1/baseline-load-sizing/v01/run-load-sizing"

  @happy @median-of-three @p99
  Scenario: Measured baseline load runs from defaults with one lever per run and reports median-of-three P99 latency
    When "ValidateBaselineReport" evaluates "benchmarks/x10-baseline-load-sizing.json"
    Then every experiment starts from defaults, changes at most one lever per run, executes 3 trials, and reports exact median-of-three P99 latency
    And all five 02-tech-stack.md section 6 flows (evse_status, session_updates, cdr_payment_invoice, trip_events_arrivals, consent_decisions) have measured throughput and RF=3 storage numbers within budget

  @happy @virtual-threads
  Scenario: Virtual-thread pinning check verifies zero pinning on Kafka and JDBC clients
    When "CheckVirtualThreadPinning" inspects JFR jdk.VirtualThreadPinned telemetry for both kafka-clients and postgresql-jdbc
    Then zero virtual-thread pinning events are recorded across both clients

  @happy @telemetry-runtime
  Scenario: Telemetry runtime decision selects Go 1.27 over Kotlin with measured P99 and RSS data
    When "EvaluateTelemetryRuntime" validates the runtime benchmark comparison
    Then Go 1.27 is selected with lower P99 latency and lower RSS memory than the alternative while enforcing the zero-Kotlin platform guardrail

  @negative @fail-closed
  Scenario: Multi-lever mutation, fewer than 3 trials, P99 regression over 10 percent, or any virtual-thread pinning event fails closed
    Given an experiment changing two levers at once, running fewer than 3 trials, regressing P99 over 10 percent, or recording a Kafka/JDBC virtual-thread pinning event
    When the X-10 validator runs
    Then it fails closed with an explicit error and zero partial approval

  @idempotency
  Scenario: Re-running the in-process median-of-three P99 load harness and baseline validation is deterministic and side-effect free
    When "RunMedianOfThree" and "ValidateBaselineReport" run repeatedly on identical inputs
    Then both runs produce identical median P99 statistics and validation outcomes
