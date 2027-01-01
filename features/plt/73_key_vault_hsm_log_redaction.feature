@PLT-40 @TR-18 @UC-PLT-54 @PLT-FS-05 @PLT-F73 @UC-PLT-BACKLOG @PLT-FS-BACKLOG @PLT-F-40
Feature: Key Vault / HSM Secret Partitioning and Log Redaction (TR-18)
  In order to protect roaming hub credentials, mTLS private keys, OAuth tokens, and driver consent records
  As the PLT Platform DevOps owner
  I want PNCP client secrets, tokens, mTLS keys, OPCP OAuth secrets, and consent records confined to dedicated HSM/Vault partitions with zero unredacted secret leakage in CI logs

  Background:
    Given the TR-18 Vault and HSM partition policy at "security/tr18-vault-hsm-policy.json"
    And the workflow verification pattern "/plt/key-vault-hsm-secrets/platform-security-resilience/mvp-1/vault-partitions-log-redaction/v01/verify-vault-redaction"

  @happy @vault-partitions
  Scenario: PNCP client_secret, tokens, mTLS keys, and OPCP OAuth reside only in HSM-backed vault partitions
    When the TR-18 policy and environment manifests across "dev", "test", "preprod", and "prod" are validated
    Then every secret reference uses the "vault://hsm-tr/partitions/" URI scheme with zero inline, file, or environment plaintext secrets
    And PNCP client_secret, OCPI tokens, Hubject/V2G mTLS private keys, and OPCP OAuth credentials each bind to their dedicated HSM partition
    And mTLS private keys are marked HSM non-exportable with CSR-only rotation

  @happy @consent-isolation
  Scenario: Consent keeps its own dedicated vault partition isolated from roaming hub workloads
    When workload access rules are evaluated across all environments
    Then the "consent" partition uses a distinct "vault://hsm-tr/partitions/ev-pnc-<env>-consent" URI separate from hub, OAuth, and PSP partitions
    And consent workloads can access only the "consent" partition and are denied access to "pncp_iop", "hub_mtls", "opcp_oauth", and "psp_secret"
    And roaming hub workloads "hub-gateway" and "ocpi-emsp" are denied access to the "consent" partition

  @happy @T-GIREVE-12 @log-redaction
  Scenario: CI log-redaction suite T-GIREVE-12 scrubs hub secrets, tokens, signatures, and private keys while preserving correlation IDs
    Given structured and unstructured log lines containing GIREVE PNCP client_secret, OCPI Token header, OPCP Bearer and OAuth tokens, payload signatures, and PEM private keys
    When the TR-18 log redactor scrubs the log stream for CI check "T-GIREVE-12"
    Then every sensitive credential, signature, and private key block is replaced with "[REDACTED]"
    And safe diagnostic metadata including "x-request-id" and "x-correlation-id" remains intact
    And the T-GIREVE-12 redacted stream verifier passes with zero leaks

  @negative @fail-closed
  Scenario: Non-vault secret URI, shared consent partition, or unredacted log leak fails closed
    Given a mutated policy or log line that places a secret outside "vault://hsm-tr/partitions/", shares the consent partition, or leaves a secret unredacted
    When TR-18 validation or T-GIREVE-12 stream verification runs
    Then validation fails closed with an explicit error and zero partial approval

  @idempotency
  Scenario: Re-running TR-18 partition validation and T-GIREVE-12 log redaction is deterministic and idempotent
    When TR-18 policy validation and T-GIREVE-12 log redaction are executed repeatedly on identical inputs
    Then validation outcomes and redacted log outputs are byte-for-byte identical across runs
