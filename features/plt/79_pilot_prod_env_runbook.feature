@PLT-46 @P4-02 @UC-PLT-57 @PLT-FS-06 @PLT-F79 @UC-PLT-BACKLOG @PLT-FS-BACKLOG @PLT-F-46
Feature: Pilot Production Environment, On-Call Runbook, and Backup Verification (P4-02)
  In order to operate the EV PnC corridor pilot safely with strict environment isolation and tested recovery
  As the PLT Platform DevOps owner
  I want a dedicated pilot production cluster and secret partition set, an on-call runbook for failed starts and payments, and an automated backup-restore verification drill

  Background:
    Given the pilot production environment spec at "pilot/prod-environment-spec.json"
    And the on-call runbook at "runbooks/pilot-prod-oncall.md"
    And the workflow verification pattern "/plt/pilot-prod-environment/evpnc-platform-infra/mvp-1/prod-cluster-oncall-runbook/v01/provision-pilot-prod"

  @happy @prod-isolation
  Scenario: Pilot production cluster and secrets are completely isolated from dev, test, and preprod
    When "CrossCheckProdIsolation" inspects "pilot/prod-environment-spec.json" and "envs/{dev,test,preprod,prod}/*.tf"
    Then the production cluster, namespace, database, cache, edge gateway, and HSM vault partitions are strictly disjoint from non-production environments
    And every production secret reference uses "vault://hsm-tr/partitions/ev-pnc-prod-*"

  @happy @oncall-runbook
  Scenario: On-call runbook covers failed charging starts, payment failures, backup restore, and escalation
    When "ValidateOnCallRunbook" checks "runbooks/pilot-prod-oncall.md"
    Then it verifies playbooks for failed charging starts (OICP/OCPI/ISO 15118 fallback), payment capture and reconciliation failures, PostgreSQL/WORM backup restore, and role-only escalation

  @happy @backup-drill
  Scenario: Backup and restore verification drill proves checksum integrity and RPO/RTO compliance
    When "RunBackupRestoreDrill" archives synthetic pilot ledger and session records and restores them into a clean target
    Then restored records match the source SHA-256 manifest 100 percent within configured RPO and RTO budgets

  @negative @fail-closed
  Scenario: Shared non-prod secrets, incomplete on-call runbook, or corrupted backup checksum fails closed
    Given a spec reusing a preprod vault partition, an on-call runbook omitting payment triage, or a tampered backup snapshot
    When validation or backup restore runs
    Then it fails closed with an explicit error and zero partial approval

  @idempotency
  Scenario: Re-running pilot production validation and backup-restore drill is deterministic and side-effect free
    When validation and backup-restore drill execute twice on identical inputs
    Then both runs return identical checksums and reports without duplicating state
