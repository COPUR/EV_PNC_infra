package onboarding_test

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/COPUR/EV_PNC_infra/internal/onboarding"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot resolve caller path")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
}

func TestPLT44GherkinAndTHubject21HubjectOnboardingRunbook(t *testing.T) {
	root := repoRoot(t)

	featurePath := filepath.Join(root, "features", "plt", "77_hubject_onboarding_runbook.feature")
	featureBytes, err := os.ReadFile(featurePath)
	if err != nil {
		t.Fatalf("expected Gherkin feature at %s: %v", featurePath, err)
	}
	featureText := string(featureBytes)
	for _, token := range []string{
		"@PLT-44",
		"@H-09",
		"@UC-PLT-40",
		"@PLT-FS-06",
		"@PLT-F77",
		"T-HUBJECT-21",
		"/plt/hub-egress-mtls/evpnc-platform-infra/mvp-1/hubject-onboarding-runbook/v01/verify-onboarding-runbook",
	} {
		if !strings.Contains(featureText, token) {
			t.Errorf("Gherkin feature missing required traceability token %q", token)
		}
	}

	runbookPath := filepath.Join(root, "runbooks", "hubject-onboarding.md")
	report, err := onboarding.ValidateHubjectOnboardingRunbook(runbookPath, root)
	if err != nil {
		t.Fatalf("T-HUBJECT-21 ValidateHubjectOnboardingRunbook failed: %v", err)
	}
	if !report.DevOpsReviewed || len(report.VerifiedSections) < 7 || len(report.VerifiedEnvs) != 4 {
		t.Fatalf("unexpected T-HUBJECT-21 report: %+v", report)
	}

	// Idempotency: second run returns identical report.
	report2, err := onboarding.ValidateHubjectOnboardingRunbook(runbookPath, root)
	if err != nil {
		t.Fatalf("second ValidateHubjectOnboardingRunbook run failed: %v", err)
	}
	if report2.DevOpsReviewed != report.DevOpsReviewed || len(report2.VerifiedSections) != len(report.VerifiedSections) {
		t.Fatalf("non-deterministic report: first=%+v second=%+v", report, report2)
	}

	// Provider ID validation happy and negative checks.
	for _, validID := range []string{"TR-TST", "TR*TST", "DE-EMP", "FR*107"} {
		if err := onboarding.ValidateProviderID(validID); err != nil {
			t.Errorf("expected valid ProviderID %q, got error: %v", validID, err)
		}
	}
	for _, invalidID := range []string{"", "TR", "tr-tst", "TR-1234", "12-ABC"} {
		if err := onboarding.ValidateProviderID(invalidID); err == nil {
			t.Errorf("expected invalid ProviderID %q to fail closed", invalidID)
		}
	}
}

func TestPLT44THubject21FailClosedCases(t *testing.T) {
	root := repoRoot(t)
	canonicalBytes, err := os.ReadFile(filepath.Join(root, "runbooks", "hubject-onboarding.md"))
	if err != nil {
		t.Fatalf("read canonical runbook: %v", err)
	}
	canonical := string(canonicalBytes)

	t.Run("missing runbook file fails closed", func(t *testing.T) {
		if _, err := onboarding.ValidateHubjectOnboardingRunbook(filepath.Join(t.TempDir(), "missing.md"), root); err == nil {
			t.Fatal("expected missing runbook file to fail closed")
		}
	})

	t.Run("missing mandatory section fails closed", func(t *testing.T) {
		for _, heading := range []string{
			"## 1. HSM-Backed mTLS CSRs",
			"## 2. Static Egress IPs",
			"## 3. Hubject Portal Flags",
			"## 4. Provider ID",
			"## 5. Acceptable Use Policy (AUP)",
			"## 6. Operational Rules",
			"## 7. DevOps Agent Review",
		} {
			mut := strings.ReplaceAll(canonical, heading, "## Removed")
			if _, err := onboarding.ValidateRunbookMarkdown(mut); err == nil {
				t.Errorf("expected omitting %q to fail closed", heading)
			}
		}
	})

	t.Run("hardcoded public IPv4 literal fails closed", func(t *testing.T) {
		mut := canonical + "\nOutbound IP: 198.51.100.42\n"
		if _, err := onboarding.ValidateRunbookMarkdown(mut); err == nil {
			t.Fatal("expected hardcoded public IPv4 literal to fail closed")
		}
	})

	t.Run("unapproved DevOps review sign-off fails closed", func(t *testing.T) {
		mut := strings.ReplaceAll(canonical, "Review Status: APPROVED (DevOps agent)", "Review Status: PENDING")
		if _, err := onboarding.ValidateRunbookMarkdown(mut); err == nil {
			t.Fatal("expected unapproved DevOps review status to fail closed")
		}
	})

	t.Run("embedded private key marker fails closed", func(t *testing.T) {
		pemMarker := strings.Join([]string{"-----BEGIN", "PRIVATE", "KEY-----"}, " ")
		mut := canonical + "\n" + pemMarker + "\n"
		if _, err := onboarding.ValidateRunbookMarkdown(mut); err == nil {
			t.Fatal("expected embedded PEM private key marker to fail closed")
		}
	})

	t.Run("missing env vault-partitions.tf fails closed", func(t *testing.T) {
		if _, err := onboarding.CrossCheckVaultAndEgress(t.TempDir()); err == nil {
			t.Fatal("expected missing envs directory to fail closed")
		}
	})

	t.Run("non-vault hub_mtls in vault-partitions.tf fails closed", func(t *testing.T) {
		tmp := t.TempDir()
		for _, env := range []string{"dev", "test", "preprod", "prod"} {
			dir := filepath.Join(tmp, "envs", env)
			if err := os.MkdirAll(dir, 0o750); err != nil {
				t.Fatal(err)
			}
			body := `locals { vault_partitions = { hub_mtls = "file:///tmp/bad.key" } }`
			if err := os.WriteFile(filepath.Join(dir, "vault-partitions.tf"), []byte(body), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := onboarding.CrossCheckVaultAndEgress(tmp); err == nil {
			t.Fatal("expected non-vault hub_mtls URI to fail closed")
		}
		if _, err := onboarding.ValidateHubjectOnboardingRunbook(filepath.Join(root, "runbooks", "hubject-onboarding.md"), tmp); err == nil {
			t.Fatal("expected ValidateHubjectOnboardingRunbook to fail closed when env manifests fail cross-check")
		}
	})

	t.Run("missing control token fails closed and RFC1918 examples allowed", func(t *testing.T) {
		mut := strings.ReplaceAll(canonical, "X-Hubject-Signature", "X-Other")
		if _, err := onboarding.ValidateRunbookMarkdown(mut); err == nil {
			t.Fatal("expected missing X-Hubject-Signature token to fail closed")
		}
		withPrivateIPs := canonical + "\nLocal lab examples: 10.0.0.1, 172.16.0.1, 192.168.1.1, 169.254.1.1, 127.0.0.1\n"
		if _, err := onboarding.ValidateRunbookMarkdown(withPrivateIPs); err != nil {
			t.Fatalf("expected RFC1918/loopback/link-local IPv4s allowed, got: %v", err)
		}
		badRunbook := filepath.Join(t.TempDir(), "bad.md")
		if err := os.WriteFile(badRunbook, []byte("# Empty\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := onboarding.ValidateHubjectOnboardingRunbook(badRunbook, root); err == nil {
			t.Fatal("expected invalid runbook file to fail closed")
		}
	})
}
