package pilotprod_test

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/COPUR/EV_PNC_infra/internal/pilotprod"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot resolve caller path")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
}

func TestPLT46GherkinProdIsolationRunbookAndBackupDrill(t *testing.T) {
	root := repoRoot(t)

	featurePath := filepath.Join(root, "features", "plt", "79_pilot_prod_env_runbook.feature")
	featureBytes, err := os.ReadFile(featurePath)
	if err != nil {
		t.Fatalf("expected Gherkin feature at %s: %v", featurePath, err)
	}
	featureText := string(featureBytes)
	for _, token := range []string{
		"@PLT-46",
		"@P4-02",
		"@UC-PLT-57",
		"@PLT-FS-06",
		"@PLT-F79",
		"/plt/pilot-prod-environment/evpnc-platform-infra/mvp-1/prod-cluster-oncall-runbook/v01/provision-pilot-prod",
	} {
		if !strings.Contains(featureText, token) {
			t.Errorf("Gherkin feature missing required traceability token %q", token)
		}
	}

	specPath := filepath.Join(root, "pilot", "prod-environment-spec.json")
	spec, err := pilotprod.LoadSpec(specPath)
	if err != nil {
		t.Fatalf("LoadSpec failed: %v", err)
	}
	if err := pilotprod.ValidateSpec(spec); err != nil {
		t.Fatalf("ValidateSpec failed: %v", err)
	}
	if err := pilotprod.CrossCheckProdIsolation(root, spec); err != nil {
		t.Fatalf("CrossCheckProdIsolation failed: %v", err)
	}

	runbookPath := filepath.Join(root, "runbooks", "pilot-prod-oncall.md")
	if err := pilotprod.ValidateOnCallRunbook(runbookPath); err != nil {
		t.Fatalf("ValidateOnCallRunbook failed: %v", err)
	}

	records := []pilotprod.BackupRecord{
		{Table: "charging_sessions", ID: "SES-PILOT-001", Payload: `{"status":"COMPLETED","kwh":22.4}`},
		{Table: "payment_ledger", ID: "PAY-PILOT-001", Payload: `{"status":"CAPTURED","amount_minor":19040,"currency":"TRY"}`},
		{Table: "consent_grants", ID: "CNS-PILOT-001", Payload: `{"status":"ACTIVE","scope":"pnc"}`},
	}
	drill1, err := pilotprod.RunBackupRestoreDrill(spec, records, false)
	if err != nil {
		t.Fatalf("RunBackupRestoreDrill failed: %v", err)
	}
	if !drill1.Verified || drill1.RestoredCount != len(records) || drill1.SourceSHA256 == "" || drill1.SourceSHA256 != drill1.RestoredSHA256 {
		t.Fatalf("unexpected backup drill report: %+v", drill1)
	}

	// Idempotency: re-running yields identical checksum and restored count.
	drill2, err := pilotprod.RunBackupRestoreDrill(spec, records, false)
	if err != nil || drill2.SourceSHA256 != drill1.SourceSHA256 || drill2.RestoredCount != drill1.RestoredCount {
		t.Fatalf("backup drill not idempotent: d1=%+v d2=%+v err=%v", drill1, drill2, err)
	}
}

func TestPLT46FailClosedCases(t *testing.T) {
	root := repoRoot(t)
	base, err := pilotprod.LoadSpec(filepath.Join(root, "pilot", "prod-environment-spec.json"))
	if err != nil {
		t.Fatalf("LoadSpec failed: %v", err)
	}

	t.Run("missing or malformed spec fails closed", func(t *testing.T) {
		if _, err := pilotprod.LoadSpec(filepath.Join(t.TempDir(), "missing.json")); err == nil {
			t.Fatal("expected missing spec to fail closed")
		}
		bad := filepath.Join(t.TempDir(), "bad.json")
		_ = os.WriteFile(bad, []byte(`{"unknown_field":1}`), 0o600)
		if _, err := pilotprod.LoadSpec(bad); err == nil {
			t.Fatal("expected unknown JSON field to fail closed")
		}
	})

	t.Run("non-prod secret URI or weak backup policy fails closed", func(t *testing.T) {
		for _, tc := range []struct {
			name   string
			mutate func(*pilotprod.Spec)
		}{
			{"wrong env", func(s *pilotprod.Spec) { s.Environment = "preprod" }},
			{"empty cluster", func(s *pilotprod.Spec) { s.Cluster.PrimaryName = "" }},
			{"same primary and standby region", func(s *pilotprod.Spec) { s.Cluster.StandbyRegion = s.Cluster.PrimaryRegion }},
			{"non-prod vault uri", func(s *pilotprod.Spec) {
				s.SecretPartitions["hub_mtls"] = "vault://hsm-tr/partitions/ev-pnc-preprod-hub-mtls"
			}},
			{"missing required partition", func(s *pilotprod.Spec) { delete(s.SecretPartitions, "psp_secret") }},
			{"backup unencrypted", func(s *pilotprod.Spec) { s.BackupPolicy.Encrypted = false }},
			{"rpo too high", func(s *pilotprod.Spec) { s.BackupPolicy.RPOMinutes = 60 }},
			{"rto too high", func(s *pilotprod.Spec) { s.BackupPolicy.RTOMinutes = 240 }},
			{"worm retention too short", func(s *pilotprod.Spec) { s.BackupPolicy.WORMRetentionMonths = 6 }},
			{"pitr disabled", func(s *pilotprod.Spec) { s.BackupPolicy.PITREnabled = false }},
		} {
			mut := base.Clone()
			tc.mutate(&mut)
			if err := pilotprod.ValidateSpec(mut); err == nil {
				t.Errorf("%s: expected ValidateSpec to fail closed", tc.name)
			}
		}
	})

	t.Run("tampered or empty backup restore drill fails closed", func(t *testing.T) {
		if _, err := pilotprod.RunBackupRestoreDrill(base, nil, false); err == nil {
			t.Fatal("expected empty records to fail closed")
		}
		records := []pilotprod.BackupRecord{{Table: "payment_ledger", ID: "PAY-1", Payload: `{"amount":100}`}}
		if _, err := pilotprod.RunBackupRestoreDrill(base, records, true); err == nil {
			t.Fatal("expected tampered backup snapshot to fail closed with checksum mismatch")
		}
	})

	t.Run("incomplete or unsafe on-call runbook fails closed", func(t *testing.T) {
		if err := pilotprod.ValidateOnCallRunbook(filepath.Join(t.TempDir(), "missing.md")); err == nil {
			t.Fatal("expected missing runbook to fail closed")
		}
		tmp := filepath.Join(t.TempDir(), "incomplete.md")
		_ = os.WriteFile(tmp, []byte("# Incomplete\n"), 0o600)
		if err := pilotprod.ValidateOnCallRunbook(tmp); err == nil {
			t.Fatal("expected incomplete runbook to fail closed")
		}

		canonical, err := os.ReadFile(filepath.Join(root, "runbooks", "pilot-prod-oncall.md"))
		if err != nil {
			t.Fatal(err)
		}
		badIP := filepath.Join(t.TempDir(), "bad-ip.md")
		_ = os.WriteFile(badIP, append(canonical, []byte("\nPublic IP: 203.0.113.10\n")...), 0o600)
		if err := pilotprod.ValidateOnCallRunbook(badIP); err == nil {
			t.Fatal("expected hardcoded public IPv4 in on-call runbook to fail closed")
		}

		pemFile := filepath.Join(t.TempDir(), "bad-pem.md")
		pemMarker := strings.Join([]string{"-----BEGIN", "PRIVATE", "KEY-----"}, " ")
		_ = os.WriteFile(pemFile, append(canonical, []byte("\n"+pemMarker+"\n")...), 0o600)
		if err := pilotprod.ValidateOnCallRunbook(pemFile); err == nil {
			t.Fatal("expected PEM private key marker in on-call runbook to fail closed")
		}
	})

	t.Run("cross-check fails closed when prod shares non-prod vault URI", func(t *testing.T) {
		tmp := t.TempDir()
		if err := pilotprod.CrossCheckProdIsolation(tmp, base); err == nil {
			t.Fatal("expected missing envs directory to fail closed")
		}
		for _, env := range []string{"dev", "test", "preprod", "prod"} {
			dir := filepath.Join(tmp, "envs", env)
			if err := os.MkdirAll(dir, 0o750); err != nil {
				t.Fatal(err)
			}
			// Deliberately reuse preprod vault URI inside prod!
			uriEnv := env
			if env == "prod" {
				uriEnv = "preprod"
			}
			vp := `locals { vault_partitions = { hub_mtls = "vault://hsm-tr/partitions/ev-pnc-` + uriEnv + `-hub-mtls", oauth_oidc = "vault://hsm-tr/partitions/ev-pnc-` + uriEnv + `-oauth-oidc", psp_secret = "vault://hsm-tr/partitions/ev-pnc-` + uriEnv + `-psp" } }`
			_ = os.WriteFile(filepath.Join(dir, "vault-partitions.tf"), []byte(vp), 0o600)
			_ = os.WriteFile(filepath.Join(dir, "main.tf"), []byte(`namespace_name = "ev-pnc-`+env+`"`), 0o600)
		}
		if err := pilotprod.CrossCheckProdIsolation(tmp, base); err == nil {
			t.Fatal("expected prod reusing preprod vault URI to fail closed")
		}
	})
}
