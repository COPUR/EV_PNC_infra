package launchslo_test

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/COPUR/EV_PNC_infra/internal/launchslo"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot resolve caller path")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
}

func TestPLT53GherkinLaunchSLOsAlertRoutingAndErrorBudget(t *testing.T) {
	root := repoRoot(t)

	featurePath := filepath.Join(root, "features", "plt", "86_launch_slos_and_alerting.feature")
	featureBytes, err := os.ReadFile(featurePath)
	if err != nil {
		t.Fatalf("expected Gherkin feature at %s: %v", featurePath, err)
	}
	featureText := string(featureBytes)
	for _, token := range []string{
		"@PLT-53",
		"@P6-02",
		"@UC-PLT-35",
		"@PLT-FS-06",
		"@PLT-F86",
		"/plt/observability-baseline/evpnc-platform-infra/mvp-1/launch-slos-alerting/v01/verify-launch-slos",
	} {
		if !strings.Contains(featureText, token) {
			t.Errorf("Gherkin feature missing required traceability token %q", token)
		}
	}

	policyPath := filepath.Join(root, "observability", "p6-02-launch-slos-alerting.json")
	policy, err := launchslo.LoadPolicy(policyPath)
	if err != nil {
		t.Fatalf("LoadPolicy failed: %v", err)
	}
	if err := launchslo.ValidatePolicy(policy); err != nil {
		t.Fatalf("ValidatePolicy failed: %v", err)
	}

	// Idempotency check.
	if err := launchslo.ValidatePolicy(policy); err != nil {
		t.Fatalf("second ValidatePolicy run failed: %v", err)
	}

	promPath := filepath.Join(root, "observability", "p6-02-prometheus-launch-slos.yaml")
	if err := launchslo.ValidatePrometheusRules(promPath, policy); err != nil {
		t.Fatalf("ValidatePrometheusRules failed: %v", err)
	}

	runbookPath := filepath.Join(root, "runbooks", "p6-02-error-budget-policy.md")
	if err := launchslo.ValidateErrorBudgetRunbook(runbookPath); err != nil {
		t.Fatalf("ValidateErrorBudgetRunbook failed: %v", err)
	}

	// Error-budget policy evaluation: healthy vs warning vs freeze.
	decHealthy, err := launchslo.EvaluateErrorBudget(policy, "session_start_success", 0.995, false)
	if err != nil || !decHealthy.FeatureReleasesAllowed || decHealthy.Action != "normal" {
		t.Fatalf("expected healthy budget to allow releases, got %+v err=%v", decHealthy, err)
	}
	decExhausted, err := launchslo.EvaluateErrorBudget(policy, "payment_success", 0.980, false)
	if err != nil || decExhausted.FeatureReleasesAllowed || !decExhausted.HotfixesAllowed || decExhausted.Action != "freeze_feature_releases" {
		t.Fatalf("expected exhausted payment SLO budget to freeze feature releases, got %+v err=%v", decExhausted, err)
	}
	decFastBurn, err := launchslo.EvaluateErrorBudget(policy, "auth_latency_p99", 0.999, true)
	if err != nil || decFastBurn.FeatureReleasesAllowed || decFastBurn.Action != "freeze_feature_releases" {
		t.Fatalf("expected active fast-burn alert to freeze feature releases, got %+v err=%v", decFastBurn, err)
	}
}

func TestPLT53FailClosedCases(t *testing.T) {
	root := repoRoot(t)
	base, err := launchslo.LoadPolicy(filepath.Join(root, "observability", "p6-02-launch-slos-alerting.json"))
	if err != nil {
		t.Fatalf("LoadPolicy failed: %v", err)
	}

	t.Run("missing or malformed policy fails closed", func(t *testing.T) {
		if _, err := launchslo.LoadPolicy(filepath.Join(t.TempDir(), "missing.json")); err == nil {
			t.Fatal("expected missing policy file to fail closed")
		}
		bad := filepath.Join(t.TempDir(), "bad.json")
		_ = os.WriteFile(bad, []byte(`{"unknown_field":true}`), 0o600)
		if _, err := launchslo.LoadPolicy(bad); err == nil {
			t.Fatal("expected unknown JSON field to fail closed")
		}
	})

	t.Run("missing SLO, invalid objective, unrouted alert, or weak error budget fails closed", func(t *testing.T) {
		for _, tc := range []struct {
			name   string
			mutate func(*launchslo.Policy)
		}{
			{"missing payment_success SLO", func(p *launchslo.Policy) {
				p.SLOs = p.SLOs[:2]
			}},
			{"invalid objective >= 100", func(p *launchslo.Policy) {
				p.SLOs[0].TargetPct = 100.0
			}},
			{"auth latency missing threshold", func(p *launchslo.Policy) {
				for i := range p.SLOs {
					if p.SLOs[i].ID == "auth_latency_p99" {
						p.SLOs[i].LatencyThresholdMs = 0
					}
				}
			}},
			{"alert routed to unknown receiver", func(p *launchslo.Policy) {
				p.Alerts[0].Receiver = "nobody"
			}},
			{"critical alert not paging on-call", func(p *launchslo.Policy) {
				for i := range p.Alerts {
					if p.Alerts[i].Severity == "critical" {
						p.Alerts[i].Receiver = "oncall-ticket"
					}
				}
			}},
			{"alert missing runbook", func(p *launchslo.Policy) {
				p.Alerts[0].Runbook = ""
			}},
			{"no paging receiver defined", func(p *launchslo.Policy) {
				for k, v := range p.Receivers {
					v.PagesOnCall = false
					p.Receivers[k] = v
				}
			}},
			{"error budget freeze disabled", func(p *launchslo.Policy) {
				p.ErrorBudgetPolicy.FreezeOnExhaustion = false
			}},
		} {
			mut := base.Clone()
			tc.mutate(&mut)
			if err := launchslo.ValidatePolicy(mut); err == nil {
				t.Errorf("%s: expected ValidatePolicy to fail closed", tc.name)
			}
		}
	})

	t.Run("invalid Prometheus rules, runbook, or EvaluateErrorBudget args fail closed", func(t *testing.T) {
		if err := launchslo.ValidatePrometheusRules(filepath.Join(t.TempDir(), "missing.yaml"), base); err == nil {
			t.Fatal("expected missing Prometheus rules file to fail closed")
		}
		badProm := filepath.Join(t.TempDir(), "bad.yaml")
		_ = os.WriteFile(badProm, []byte("kind: PrometheusRule\n"), 0o600)
		if err := launchslo.ValidatePrometheusRules(badProm, base); err == nil {
			t.Fatal("expected Prometheus rules missing declared alert names to fail closed")
		}

		if err := launchslo.ValidateErrorBudgetRunbook(filepath.Join(t.TempDir(), "missing.md")); err == nil {
			t.Fatal("expected missing error-budget runbook to fail closed")
		}
		badMD := filepath.Join(t.TempDir(), "bad.md")
		_ = os.WriteFile(badMD, []byte("# Empty\n"), 0o600)
		if err := launchslo.ValidateErrorBudgetRunbook(badMD); err == nil {
			t.Fatal("expected incomplete error-budget runbook to fail closed")
		}

		if _, err := launchslo.EvaluateErrorBudget(base, "unknown_slo", 0.99, false); err == nil {
			t.Fatal("expected unknown SLO ID to fail closed")
		}
		if _, err := launchslo.EvaluateErrorBudget(base, "payment_success", 1.5, false); err == nil {
			t.Fatal("expected out-of-range observed ratio > 1.0 to fail closed")
		}
	})
}
