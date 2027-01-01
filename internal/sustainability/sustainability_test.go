package sustainability_test

import (
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/COPUR/EV_PNC_infra/internal/sustainability"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot resolve caller path")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
}

func TestPLT6GherkinSustainabilityProxyMetricsScaleToZeroAndSUS01BP01(t *testing.T) {
	root := repoRoot(t)

	featurePath := filepath.Join(root, "features", "plt", "18_sustainability_scale_to_zero.feature")
	featureBytes, err := os.ReadFile(featurePath)
	if err != nil {
		t.Fatalf("expected Gherkin feature at %s: %v", featurePath, err)
	}
	featureText := string(featureBytes)
	for _, token := range []string{
		"@PLT-6",
		"@X-11",
		"@UC-PLT-16",
		"@PLT-FS-06",
		"@PLT-F18",
		"/plt/sustainability-metrics/evpnc-platform-infra/mvp-1/nonprod-scale-to-zero/v01/scale-nonprod-to-zero",
	} {
		if !strings.Contains(featureText, token) {
			t.Errorf("Gherkin feature missing required traceability token %q", token)
		}
	}

	policyPath := filepath.Join(root, "observability", "x-11-sustainability-scale-to-zero.json")
	policy, err := sustainability.LoadPolicy(policyPath)
	if err != nil {
		t.Fatalf("LoadPolicy failed: %v", err)
	}
	if err := sustainability.ValidatePolicy(policy); err != nil {
		t.Fatalf("ValidatePolicy failed: %v", err)
	}

	// Idempotency check.
	if err := sustainability.ValidatePolicy(policy); err != nil {
		t.Fatalf("second ValidatePolicy run failed: %v", err)
	}

	promPath := filepath.Join(root, "observability", "x-11-prometheus-sustainability-rules.yaml")
	if err := sustainability.ValidatePrometheusRules(promPath, policy); err != nil {
		t.Fatalf("ValidatePrometheusRules failed: %v", err)
	}

	runbookPath := filepath.Join(root, "runbooks", "x-11-sustainability-provider-selection.md")
	if err := sustainability.ValidateProviderSelectionRunbook(runbookPath); err != nil {
		t.Fatalf("ValidateProviderSelectionRunbook failed: %v", err)
	}

	// Proxy metric calculation: 250 CPU-s and 1.5 GB across 5,000 sessions -> 50 CPU-s / 1k and 0.30 GB / 1k.
	pm, err := sustainability.ComputeProxyMetrics(250.0, 1.5, 5000)
	if err != nil {
		t.Fatalf("ComputeProxyMetrics failed: %v", err)
	}
	if math.Abs(pm.CPUSecondsPer1kSessions-50.0) > 1e-6 || math.Abs(pm.GBStoredPer1kSessions-0.30) > 1e-6 {
		t.Fatalf("unexpected proxy metrics: %+v", pm)
	}

	// Scale-to-zero schedule evaluation:
	// 1) preprod on weekday inside test window (10:00 UTC+3) -> active replicas > 0
	inWin, err := sustainability.EvaluateReplicaTarget(policy, "preprod", 2, 10, false)
	if err != nil || inWin.DesiredReplicas == 0 || inWin.Reason != "active_test_window" {
		t.Fatalf("expected preprod active inside weekday test window, got %+v err=%v", inWin, err)
	}
	// 2) preprod outside test window (22:00 UTC+3) without override -> 0 replicas
	outWin, err := sustainability.EvaluateReplicaTarget(policy, "preprod", 2, 22, false)
	if err != nil || outWin.DesiredReplicas != 0 || outWin.Reason != "idle_scale_to_zero" {
		t.Fatalf("expected preprod to scale to 0 outside test window, got %+v err=%v", outWin, err)
	}
	// 3) preprod on weekend (Saturday=6) without override -> 0 replicas
	weekend, err := sustainability.EvaluateReplicaTarget(policy, "preprod", 6, 11, false)
	if err != nil || weekend.DesiredReplicas != 0 || weekend.Reason != "idle_scale_to_zero" {
		t.Fatalf("expected preprod to scale to 0 on weekend, got %+v err=%v", weekend, err)
	}
	// 4) preprod outside test window WITH active test override -> active replicas preserved
	override, err := sustainability.EvaluateReplicaTarget(policy, "preprod", 6, 22, true)
	if err != nil || override.DesiredReplicas == 0 || override.Reason != "test_window_override" {
		t.Fatalf("expected test override to keep preprod replicas active, got %+v err=%v", override, err)
	}
	// 5) prod NEVER scales to zero even outside test windows
	prodTarget, err := sustainability.EvaluateReplicaTarget(policy, "prod", 6, 3, false)
	if err != nil || prodTarget.DesiredReplicas < 2 || prodTarget.Reason != "production_always_on" {
		t.Fatalf("expected prod always on with >=2 replicas, got %+v err=%v", prodTarget, err)
	}
}

func TestPLT6FailClosedCases(t *testing.T) {
	root := repoRoot(t)
	base, err := sustainability.LoadPolicy(filepath.Join(root, "observability", "x-11-sustainability-scale-to-zero.json"))
	if err != nil {
		t.Fatalf("LoadPolicy failed: %v", err)
	}

	t.Run("missing or malformed policy fails closed", func(t *testing.T) {
		if _, err := sustainability.LoadPolicy(filepath.Join(t.TempDir(), "missing.json")); err == nil {
			t.Fatal("expected missing policy file to fail closed")
		}
		bad := filepath.Join(t.TempDir(), "bad.json")
		_ = os.WriteFile(bad, []byte(`{"unknown_field":true}`), 0o600)
		if _, err := sustainability.LoadPolicy(bad); err == nil {
			t.Fatal("expected unknown field in policy JSON to fail closed")
		}
	})

	t.Run("mutated policy invariants fail closed", func(t *testing.T) {
		noCard := base
		noCard.CardID = "WRONG"
		if err := sustainability.ValidatePolicy(noCard); err == nil {
			t.Fatal("expected wrong CardID to fail closed")
		}

		fewerServices := base
		fewerServices.Services = base.Services[:1]
		if err := sustainability.ValidatePolicy(fewerServices); err == nil {
			t.Fatal("expected missing required core services to fail closed")
		}

		badBudget := base
		badBudget.Services = append([]sustainability.ServiceDashboardSpec(nil), base.Services...)
		badBudget.Services[0].MaxCPUSecondsPer1kSessions = 0
		if err := sustainability.ValidatePolicy(badBudget); err == nil {
			t.Fatal("expected non-positive CPU budget to fail closed")
		}

		nonZeroPreprod := base
		nonZeroPreprod.Environments = append([]sustainability.EnvironmentScaleRule(nil), base.Environments...)
		for i := range nonZeroPreprod.Environments {
			if nonZeroPreprod.Environments[i].Environment == "preprod" {
				nonZeroPreprod.Environments[i].IdleReplicas = 1
			}
		}
		if err := sustainability.ValidatePolicy(nonZeroPreprod); err == nil {
			t.Fatal("expected preprod IdleReplicas > 0 to fail closed")
		}

		prodScaleZero := base
		prodScaleZero.Environments = append([]sustainability.EnvironmentScaleRule(nil), base.Environments...)
		for i := range prodScaleZero.Environments {
			if prodScaleZero.Environments[i].Environment == "prod" {
				prodScaleZero.Environments[i].ScaleToZeroEnabled = true
			}
		}
		if err := sustainability.ValidatePolicy(prodScaleZero); err == nil {
			t.Fatal("expected prod ScaleToZeroEnabled=true to fail closed")
		}

		noSUS := base
		noSUS.ProviderSelection.PracticeID = ""
		if err := sustainability.ValidatePolicy(noSUS); err == nil {
			t.Fatal("expected missing SUS01-BP01 practice ID to fail closed")
		}

		noUID := base
		noUID.DashboardUID = ""
		if err := sustainability.ValidatePolicy(noUID); err == nil {
			t.Fatal("expected missing DashboardUID to fail closed")
		}

		dupSvc := base
		dupSvc.Services = append(append([]sustainability.ServiceDashboardSpec(nil), base.Services...), base.Services[0])
		if err := sustainability.ValidatePolicy(dupSvc); err == nil {
			t.Fatal("expected duplicate service to fail closed")
		}

		badPanel := base
		badPanel.Services = append([]sustainability.ServiceDashboardSpec(nil), base.Services...)
		badPanel.Services[0].CPUMetricPanel = "wrong_metric"
		if err := sustainability.ValidatePolicy(badPanel); err == nil {
			t.Fatal("expected wrong CPU metric panel to fail closed")
		}

		badWin := base
		badWin.Environments = append([]sustainability.EnvironmentScaleRule(nil), base.Environments...)
		badWin.Environments[0].TestWindowStartHourUTC3 = 20
		badWin.Environments[0].TestWindowEndHourUTC3 = 8
		if err := sustainability.ValidatePolicy(badWin); err == nil {
			t.Fatal("expected inverted test window hours to fail closed")
		}

		noPreprod := base
		noPreprod.Environments = []sustainability.EnvironmentScaleRule{base.Environments[3]}
		if err := sustainability.ValidatePolicy(noPreprod); err == nil {
			t.Fatal("expected missing preprod environment to fail closed")
		}

		noDisc := base
		noDisc.ProviderSelection.RequiredDisclosures = []string{"annual_pue"}
		if err := sustainability.ValidatePolicy(noDisc); err == nil {
			t.Fatal("expected missing required SUS01-BP01 disclosures to fail closed")
		}
	})

	t.Run("invalid ComputeProxyMetrics and EvaluateReplicaTarget inputs fail closed", func(t *testing.T) {
		if _, err := sustainability.ComputeProxyMetrics(-1, 1.0, 100); err == nil {
			t.Fatal("expected negative CPU seconds to fail closed")
		}
		if _, err := sustainability.ComputeProxyMetrics(10, -0.5, 100); err == nil {
			t.Fatal("expected negative GB stored to fail closed")
		}
		if _, err := sustainability.ComputeProxyMetrics(10, 1.0, 0); err == nil {
			t.Fatal("expected zero sessions to fail closed")
		}
		if _, err := sustainability.EvaluateReplicaTarget(base, "unknown-env", 2, 10, false); err == nil {
			t.Fatal("expected unknown environment to fail closed")
		}
		if _, err := sustainability.EvaluateReplicaTarget(base, "preprod", 9, 10, false); err == nil {
			t.Fatal("expected invalid weekday to fail closed")
		}
		if _, err := sustainability.EvaluateReplicaTarget(base, "preprod", 2, 25, false); err == nil {
			t.Fatal("expected invalid hour to fail closed")
		}
	})

	t.Run("incomplete Prometheus rules or runbook fails closed", func(t *testing.T) {
		if err := sustainability.ValidatePrometheusRules(filepath.Join(t.TempDir(), "missing.yaml"), base); err == nil {
			t.Fatal("expected missing Prometheus rules to fail closed")
		}
		badProm := filepath.Join(t.TempDir(), "bad-prom.yaml")
		_ = os.WriteFile(badProm, []byte("groups: []\n"), 0o600)
		if err := sustainability.ValidatePrometheusRules(badProm, base); err == nil {
			t.Fatal("expected incomplete Prometheus rules to fail closed")
		}

		if err := sustainability.ValidateProviderSelectionRunbook(filepath.Join(t.TempDir(), "missing.md")); err == nil {
			t.Fatal("expected missing runbook to fail closed")
		}
		badRB := filepath.Join(t.TempDir(), "bad.md")
		_ = os.WriteFile(badRB, []byte("# Incomplete\n"), 0o600)
		if err := sustainability.ValidateProviderSelectionRunbook(badRB); err == nil {
			t.Fatal("expected incomplete runbook to fail closed")
		}
	})
}
