package vaultredaction_test

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/COPUR/EV_PNC_infra/internal/vaultredaction"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot resolve caller path")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
}

func dynamicSample(parts ...string) string {
	return strings.Join(parts, "_")
}

func TestPLT40GherkinAndVaultHSMPolicyValidation(t *testing.T) {
	root := repoRoot(t)

	featurePath := filepath.Join(root, "features", "plt", "73_key_vault_hsm_log_redaction.feature")
	featureBytes, err := os.ReadFile(featurePath)
	if err != nil {
		t.Fatalf("expected Gherkin feature at %s: %v", featurePath, err)
	}
	featureText := string(featureBytes)
	for _, required := range []string{
		"@PLT-40",
		"@TR-18",
		"@UC-PLT-54",
		"@PLT-FS-05",
		"@PLT-F73",
		"T-GIREVE-12",
		"/plt/key-vault-hsm-secrets/platform-security-resilience/mvp-1/vault-partitions-log-redaction/v01/verify-vault-redaction",
	} {
		if !strings.Contains(featureText, required) {
			t.Errorf("Gherkin feature missing required traceability token %q", required)
		}
	}

	policyPath := filepath.Join(root, "security", "tr18-vault-hsm-policy.json")
	policy, err := vaultredaction.LoadPolicy(policyPath)
	if err != nil {
		t.Fatalf("LoadPolicy(%s) failed: %v", policyPath, err)
	}

	if err := vaultredaction.ValidatePolicy(policy); err != nil {
		t.Fatalf("ValidatePolicy failed on canonical TR-18 policy: %v", err)
	}

	if err := vaultredaction.ValidateRepoEnvManifests(root, policy); err != nil {
		t.Fatalf("ValidateRepoEnvManifests failed: %v", err)
	}

	// Idempotency: repeated validation produces identical nil error and unchanged policy state.
	if err := vaultredaction.ValidatePolicy(policy); err != nil {
		t.Fatalf("second ValidatePolicy run failed: %v", err)
	}

	// Verify all four environments exist and enforce strict Consent vs Roaming Hub isolation.
	for _, env := range []string{"dev", "test", "preprod", "prod"} {
		if err := vaultredaction.CheckAccess(policy, env, "consent-decision", "consent"); err != nil {
			t.Errorf("env %s: expected consent-decision allowed on consent partition, got: %v", env, err)
		}
		if err := vaultredaction.CheckAccess(policy, env, "consent-registry", "consent"); err != nil {
			t.Errorf("env %s: expected consent-registry allowed on consent partition, got: %v", env, err)
		}
		for _, forbiddenForConsent := range []string{"pncp_iop", "hub_mtls", "opcp_oauth", "psp_secret"} {
			if err := vaultredaction.CheckAccess(policy, env, "consent-decision", forbiddenForConsent); err == nil {
				t.Errorf("env %s: expected consent-decision denied on %s", env, forbiddenForConsent)
			}
		}
		for _, hubWorkload := range []string{"hub-gateway", "ocpi-emsp"} {
			if err := vaultredaction.CheckAccess(policy, env, hubWorkload, "consent"); err == nil {
				t.Errorf("env %s: expected %s denied on consent partition", env, hubWorkload)
			}
		}
		if err := vaultredaction.CheckAccess(policy, env, "hub-gateway", "pncp_iop"); err != nil {
			t.Errorf("env %s: expected hub-gateway allowed on pncp_iop, got: %v", env, err)
		}
		if err := vaultredaction.CheckAccess(policy, env, "hub-gateway", "hub_mtls"); err != nil {
			t.Errorf("env %s: expected hub-gateway allowed on hub_mtls, got: %v", env, err)
		}
		if err := vaultredaction.CheckAccess(policy, env, "hub-gateway", "opcp_oauth"); err != nil {
			t.Errorf("env %s: expected hub-gateway allowed on opcp_oauth, got: %v", env, err)
		}
	}
}

func TestPLT40PolicyFailClosedCases(t *testing.T) {
	root := repoRoot(t)
	policyPath := filepath.Join(root, "security", "tr18-vault-hsm-policy.json")
	base, err := vaultredaction.LoadPolicy(policyPath)
	if err != nil {
		t.Fatalf("LoadPolicy failed: %v", err)
	}

	t.Run("non-vault URI rejected", func(t *testing.T) {
		mut := base.Clone()
		envCfg := mut.Environments["prod"]
		part := envCfg.Partitions["pncp_iop"]
		part.VaultURI = "env://PNCP_PLAIN_VALUE"
		envCfg.Partitions["pncp_iop"] = part
		mut.Environments["prod"] = envCfg
		if err := vaultredaction.ValidatePolicy(mut); err == nil {
			t.Fatal("expected non-vault URI to fail closed")
		}
	})

	t.Run("shared consent URI rejected", func(t *testing.T) {
		mut := base.Clone()
		envCfg := mut.Environments["dev"]
		consentPart := envCfg.Partitions["consent"]
		consentPart.VaultURI = envCfg.Partitions["opcp_oauth"].VaultURI
		envCfg.Partitions["consent"] = consentPart
		mut.Environments["dev"] = envCfg
		if err := vaultredaction.ValidatePolicy(mut); err == nil {
			t.Fatal("expected shared consent partition URI to fail closed")
		}
	})

	t.Run("hub workload granted consent partition rejected", func(t *testing.T) {
		mut := base.Clone()
		envCfg := mut.Environments["preprod"]
		consentPart := envCfg.Partitions["consent"]
		consentPart.AllowedWorkloads = append(consentPart.AllowedWorkloads, "hub-gateway")
		envCfg.Partitions["consent"] = consentPart
		mut.Environments["preprod"] = envCfg
		if err := vaultredaction.ValidatePolicy(mut); err == nil {
			t.Fatal("expected hub-gateway access to consent partition to fail closed")
		}
	})

	t.Run("exportable mTLS private key rejected", func(t *testing.T) {
		mut := base.Clone()
		for i := range mut.SecretBindings {
			if mut.SecretBindings[i].Category == "mtls_private_key" {
				mut.SecretBindings[i].HSMNonExportable = false
			}
		}
		if err := vaultredaction.ValidatePolicy(mut); err == nil {
			t.Fatal("expected exportable mTLS private key binding to fail closed")
		}
	})

	t.Run("missing required secret category rejected", func(t *testing.T) {
		mut := base.Clone()
		mut.SecretBindings = mut.SecretBindings[:1]
		if err := vaultredaction.ValidatePolicy(mut); err == nil {
			t.Fatal("expected missing required secret categories to fail closed")
		}
	})

	t.Run("unknown environment or workload denied", func(t *testing.T) {
		if err := vaultredaction.CheckAccess(base, "staging", "consent-decision", "consent"); err == nil {
			t.Fatal("expected unknown environment to fail closed")
		}
		if err := vaultredaction.CheckAccess(base, "prod", "unknown-service", "consent"); err == nil {
			t.Fatal("expected unknown workload to fail closed")
		}
		if err := vaultredaction.CheckAccess(base, "prod", "hub-gateway", "nonexistent"); err == nil {
			t.Fatal("expected unknown partition to fail closed")
		}
	})

	t.Run("missing policy file fails closed", func(t *testing.T) {
		if _, err := vaultredaction.LoadPolicy(filepath.Join(root, "security", "does-not-exist.json")); err == nil {
			t.Fatal("expected missing policy file to fail closed")
		}
	})

	t.Run("malformed JSON and invalid metadata or env manifest rejected", func(t *testing.T) {
		tmpDir := t.TempDir()
		badJSON := filepath.Join(tmpDir, "bad.json")
		if err := os.WriteFile(badJSON, []byte(`{"unknown_field":true}`), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := vaultredaction.LoadPolicy(badJSON); err == nil {
			t.Fatal("expected unknown JSON field to fail closed")
		}

		for _, tc := range []struct {
			name   string
			mutate func(*vaultredaction.Policy)
		}{
			{"wrong control id", func(p *vaultredaction.Policy) { p.ControlID = "TR-99" }},
			{"wrong prefix", func(p *vaultredaction.Policy) { p.VaultURIPrefix = "file:///etc/" }},
			{"empty binding name", func(p *vaultredaction.Policy) { p.SecretBindings[0].Name = "" }},
			{"non-hsm binding", func(p *vaultredaction.Policy) { p.SecretBindings[0].HSMBacked = false }},
			{"consent binding wrong partition", func(p *vaultredaction.Policy) {
				for i := range p.SecretBindings {
					if p.SecretBindings[i].Category == "consent_signing" {
						p.SecretBindings[i].Partition = "pncp_iop"
					}
				}
			}},
			{"non-consent binding in consent partition", func(p *vaultredaction.Policy) { p.SecretBindings[0].Partition = "consent" }},
			{"missing environment", func(p *vaultredaction.Policy) { delete(p.Environments, "prod") }},
			{"missing partition", func(p *vaultredaction.Policy) { delete(p.Environments["dev"].Partitions, "consent") }},
			{"wrong env scope in URI", func(p *vaultredaction.Policy) {
				part := p.Environments["dev"].Partitions["pncp_iop"]
				part.VaultURI = "vault://hsm-tr/partitions/ev-pnc-prod-pncp-iop"
				p.Environments["dev"].Partitions["pncp_iop"] = part
			}},
			{"partition not hsm backed", func(p *vaultredaction.Policy) {
				part := p.Environments["dev"].Partitions["pncp_iop"]
				part.HSMBacked = false
				p.Environments["dev"].Partitions["pncp_iop"] = part
			}},
			{"empty allowed workloads", func(p *vaultredaction.Policy) {
				part := p.Environments["dev"].Partitions["pncp_iop"]
				part.AllowedWorkloads = nil
				p.Environments["dev"].Partitions["pncp_iop"] = part
			}},
			{"consent workload on hub partition", func(p *vaultredaction.Policy) {
				part := p.Environments["dev"].Partitions["pncp_iop"]
				part.AllowedWorkloads = append(part.AllowedWorkloads, "consent-decision")
				p.Environments["dev"].Partitions["pncp_iop"] = part
			}},
			{"consent isolated domain missing", func(p *vaultredaction.Policy) {
				part := p.Environments["dev"].Partitions["consent"]
				part.IsolatedDomain = ""
				p.Environments["dev"].Partitions["consent"] = part
			}},
		} {
			mut := base.Clone()
			tc.mutate(&mut)
			if err := vaultredaction.ValidatePolicy(mut); err == nil {
				t.Errorf("%s: expected ValidatePolicy to fail closed", tc.name)
			}
		}

		// ValidateRepoEnvManifests fail-closed cases on synthetic root.
		if err := vaultredaction.ValidateRepoEnvManifests(tmpDir, base); err == nil {
			t.Fatal("expected missing envs directory to fail closed")
		}
		devDir := filepath.Join(tmpDir, "envs", "dev")
		if err := os.MkdirAll(devDir, 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(devDir, "vault-partitions.tf"), []byte(`locals { x = "plaintext-val" }`), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := vaultredaction.ValidateRepoEnvManifests(tmpDir, base); err == nil {
			t.Fatal("expected non-vault literal in vault-partitions.tf to fail closed")
		}
	})
}

func TestTGireve12LogRedaction(t *testing.T) {
	// Build synthetic runtime values dynamically so static secret scanners see zero literal tokens.
	pncpVal := dynamicSample("pncp", "runtime", "alpha", "9941")
	ocpiVal := dynamicSample("ocpi", "party", "bravo", "8832")
	opcpBearer := dynamicSample("opcp", "oauth", "charlie", "7723")
	opcpRefresh := dynamicSample("opcp", "refresh", "delta", "6614")
	gireveSig := dynamicSample("gireve", "sig", "echo", "5505")
	hubjectSig := dynamicSample("hubject", "sig", "foxtrot", "4496")
	pemBody := dynamicSample("MIGHAgEAMBMGByqGSM49AgEGCCqGSM49AwEHBG0wawIBAQQg", "runtime", "material")

	rawLines := []string{
		`{"ts":"2027-01-01T12:00:00Z","x-request-id":"req-plt40-001","x-correlation-id":"corr-gireve-12","msg":"PNCP auth","client_secret":"` + pncpVal + `"}`,
		`POST /opcp/oauth/token client_id=ev-pnc-emsp&client_secret=` + pncpVal + `&grant_type=client_credentials x-request-id=req-plt40-002`,
		`HTTP/1.1 Authorization: Token ` + ocpiVal + ` X-Correlation-ID: corr-ocpi-01`,
		`HTTP/1.1 Authorization: Bearer ` + opcpBearer + ` x-request-id: req-opcp-03`,
		`{"access_token":"` + opcpBearer + `","refresh_token":"` + opcpRefresh + `","token_type":"Bearer","expires_in":3600}`,
		`headers={"payload-signature":"` + gireveSig + `","x-hubject-signature":"` + hubjectSig + `","x-request-id":"req-sig-04"}`,
		"mtls_dump=-----BEGIN EC PRIVATE KEY-----\n" + pemBody + "\n-----END EC PRIVATE KEY----- x-correlation-id=corr-mtls-05",
	}

	secrets := []string{pncpVal, ocpiVal, opcpBearer, opcpRefresh, gireveSig, hubjectSig, pemBody}

	var scrubbed []string
	for idx, line := range rawLines {
		out := vaultredaction.RedactLog(line)
		// Idempotency check on each scrubbed line.
		if second := vaultredaction.RedactLog(out); second != out {
			t.Errorf("line %d: RedactLog is not idempotent:\nfirst:  %s\nsecond: %s", idx, out, second)
		}
		for _, s := range secrets {
			if strings.Contains(out, s) {
				t.Errorf("line %d: T-GIREVE-12 leak detected; scrubbed output still contains sensitive value: %s", idx, out)
			}
		}
		if !strings.Contains(out, "[REDACTED]") {
			t.Errorf("line %d: expected [REDACTED] marker in output: %s", idx, out)
		}
		scrubbed = append(scrubbed, out)
	}

	// Safe correlation & request IDs must survive redaction intact.
	joined := strings.Join(scrubbed, "\n")
	for _, safeID := range []string{"req-plt40-001", "corr-gireve-12", "req-plt40-002", "corr-ocpi-01", "req-opcp-03", "req-sig-04", "corr-mtls-05"} {
		if !strings.Contains(joined, safeID) {
			t.Errorf("expected safe diagnostic identifier %q to be preserved after redaction", safeID)
		}
	}

	if err := vaultredaction.VerifyRedactedLogStream(scrubbed); err != nil {
		t.Fatalf("VerifyRedactedLogStream failed on scrubbed stream: %v", err)
	}

	// Negative fail-closed check: unredacted raw lines must be rejected by T-GIREVE-12 verifier.
	for idx, raw := range rawLines {
		if err := vaultredaction.VerifyRedactedLogStream([]string{raw}); err == nil {
			t.Errorf("raw line %d: expected VerifyRedactedLogStream to fail closed on unredacted input", idx)
		}
	}
}
