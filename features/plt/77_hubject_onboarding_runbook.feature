@PLT-44 @H-09 @UC-PLT-40 @PLT-FS-06 @PLT-F77 @UC-PLT-BACKLOG @PLT-FS-BACKLOG @PLT-F-44
Feature: Hubject Onboarding Runbook (H-09 / T-HUBJECT-21)
  In order to onboard the EV PnC platform onto Hubject QA and PROD cleanly, repeatably, and without leaking credentials or public IPs
  As the PLT Platform DevOps owner
  I want a reviewed Hubject onboarding runbook covering CSRs, static egress IPs, portal flags, Provider ID, AUP limits, and operational rules verified in CI

  Background:
    Given the Hubject onboarding runbook at "runbooks/hubject-onboarding.md"
    And the workflow verification pattern "/plt/hub-egress-mtls/evpnc-platform-infra/mvp-1/hubject-onboarding-runbook/v01/verify-onboarding-runbook"

  @happy @T-HUBJECT-21
  Scenario: Hubject onboarding runbook covers CSRs, IPs, portal flags, Provider ID, AUP limits, ops rules, and DevOps review
    When CI validation "T-HUBJECT-21" parses "runbooks/hubject-onboarding.md"
    Then the runbook defines HSM-backed mTLS CSR generation and rotation ("TR-18"), static NAT egress IP allow-listing ("TR-17"), Hubject portal flags, eMSP Provider ID format, AUP per-minute rate limits, and operational cutover/incident rules
    And the runbook records the DevOps agent review checklist and sign-off with strict role-only anonymity

  @happy @infra-cross-check
  Scenario: Runbook HSM partition and static egress references stay aligned with environment manifests
    When "T-HUBJECT-21" cross-checks "runbooks/hubject-onboarding.md" against "envs/{dev,test,preprod,prod}/vault-partitions.tf"
    Then every environment references an HSM-backed "hub_mtls" partition URI and parameter-store NAT egress allocation reference with zero hardcoded public IPv4 literals or private keys

  @negative @fail-closed
  Scenario: Incomplete runbook, missing DevOps review, invalid Provider ID, or hardcoded public IP fails closed
    Given a runbook missing a required T-HUBJECT-21 section, missing DevOps review sign-off, containing an invalid Provider ID, or embedding a public IPv4 literal
    When "ValidateHubjectOnboardingRunbook" runs
    Then validation fails closed with an explicit error and zero partial approval

  @idempotency
  Scenario: Re-running T-HUBJECT-21 runbook validation is deterministic and side-effect free
    When "ValidateHubjectOnboardingRunbook" executes repeatedly on the canonical runbook
    Then every run produces identical results and mutates no files
