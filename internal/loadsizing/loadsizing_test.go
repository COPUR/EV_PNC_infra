package loadsizing_test

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/COPUR/EV_PNC_infra/internal/loadsizing"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot resolve caller path")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
}

func TestPLT5GherkinBaselineSizingPinningAndTelemetryDecision(t *testing.T) {
	root := repoRoot(t)

	featurePath := filepath.Join(root, "features", "plt", "17_baseline_load_and_sizing.feature")
	featureBytes, err := os.ReadFile(featurePath)
	if err != nil {
		t.Fatalf("expected Gherkin feature at %s: %v", featurePath, err)
	}
	featureText := string(featureBytes)
	for _, token := range []string{
		"@PLT-5",
		"@X-10",
		"@UC-PLT-15",
		"@PLT-FS-06",
		"@PLT-F17",
		"/plt/baseline-load-sizing/evpnc-platform-infra/mvp-1/baseline-load-sizing/v01/run-load-sizing",
	} {
		if !strings.Contains(featureText, token) {
			t.Errorf("Gherkin feature missing traceability token %q", token)
		}
	}

	baselinePath := filepath.Join(root, "benchmarks", "x10-baseline-load-sizing.json")
	report, err := loadsizing.LoadBaseline(baselinePath)
	if err != nil {
		t.Fatalf("LoadBaseline failed: %v", err)
	}
	if err := loadsizing.ValidateBaselineReport(report); err != nil {
		t.Fatalf("ValidateBaselineReport failed: %v", err)
	}

	// Idempotency: repeated validation produces identical nil error.
	if err := loadsizing.ValidateBaselineReport(report); err != nil {
		t.Fatalf("second ValidateBaselineReport failed: %v", err)
	}

	// Verify human-readable sizing report aligns with 02-tech-stack.md section 6.
	mdPath := filepath.Join(root, "runbooks", "x10-baseline-load-sizing-report.md")
	if err := loadsizing.ValidateMarkdownReport(mdPath); err != nil {
		t.Fatalf("ValidateMarkdownReport failed: %v", err)
	}

	// Execute live deterministic median-of-three P99 calculation.
	med, err := loadsizing.ComputeMedianOfThree([3]float64{18.4, 14.2, 16.0})
	if err != nil || med != 16.0 {
		t.Fatalf("expected median-of-three 16.0, got %v (err=%v)", med, err)
	}

	// Check Layer 2 regression budget (<= 10% P99 regression passes, > 10% fails closed).
	if err := loadsizing.CheckP99RegressionBudget(16.0, 17.5); err != nil {
		t.Fatalf("expected +9.4%% P99 within 10%% budget, got: %v", err)
	}
	if err := loadsizing.CheckP99RegressionBudget(16.0, 18.0); err == nil {
		t.Fatal("expected +12.5% P99 regression to fail closed")
	}

	// Live bounded in-process harness run (3 trials of 200 synthetic requests).
	live, err := loadsizing.RunBoundedLoadHarness(3, 200)
	if err != nil {
		t.Fatalf("RunBoundedLoadHarness failed: %v", err)
	}
	if len(live.TrialP99Ms) != 3 || live.MedianP99Ms <= 0 || live.TotalProcessed != 600 {
		t.Fatalf("unexpected live harness result: %+v", live)
	}
}

func TestPLT5FailClosedCases(t *testing.T) {
	root := repoRoot(t)
	base, err := loadsizing.LoadBaseline(filepath.Join(root, "benchmarks", "x10-baseline-load-sizing.json"))
	if err != nil {
		t.Fatalf("LoadBaseline failed: %v", err)
	}

	t.Run("missing or malformed JSON fails closed", func(t *testing.T) {
		if _, err := loadsizing.LoadBaseline(filepath.Join(t.TempDir(), "missing.json")); err == nil {
			t.Fatal("expected missing baseline JSON to fail closed")
		}
		bad := filepath.Join(t.TempDir(), "bad.json")
		_ = os.WriteFile(bad, []byte(`{"unknown_key":true}`), 0o600)
		if _, err := loadsizing.LoadBaseline(bad); err == nil {
			t.Fatal("expected unknown JSON key to fail closed")
		}
	})

	t.Run("multi-lever experiment, wrong trial count, pinning, or Kotlin selection fails closed", func(t *testing.T) {
		for _, tc := range []struct {
			name   string
			mutate func(*loadsizing.BaselineReport)
		}{
			{"two levers changed in one run", func(r *loadsizing.BaselineReport) {
				r.Experiments[1].LeversChanged = []string{"kafka_linger_ms", "db_pool_size"}
			}},
			{"fewer than 3 trials", func(r *loadsizing.BaselineReport) {
				r.Experiments[0].TrialP99Ms = []float64{12.0, 13.0}
			}},
			{"wrong reported median p99", func(r *loadsizing.BaselineReport) {
				r.Experiments[0].MedianP99Ms = 999.0
			}},
			{"p99 exceeds budget", func(r *loadsizing.BaselineReport) {
				r.Experiments[0].P99BudgetMs = 1.0
			}},
			{"kafka virtual-thread pinning detected", func(r *loadsizing.BaselineReport) {
				r.VirtualThreadPinning.KafkaPinningEvents = 2
			}},
			{"jdbc virtual-thread pinning detected", func(r *loadsizing.BaselineReport) {
				r.VirtualThreadPinning.JDBCPinningEvents = 1
			}},
			{"jfr probe disabled", func(r *loadsizing.BaselineReport) {
				r.VirtualThreadPinning.JFREventEnabled = false
			}},
			{"kotlin selected violates guardrail", func(r *loadsizing.BaselineReport) {
				r.TelemetryRuntimeDecision.SelectedRuntime = "Kotlin"
			}},
			{"missing required section 6 flow", func(r *loadsizing.BaselineReport) {
				r.SizingFlows = r.SizingFlows[:2]
			}},
		} {
			mut := base.Clone()
			tc.mutate(&mut)
			if err := loadsizing.ValidateBaselineReport(mut); err == nil {
				t.Errorf("%s: expected ValidateBaselineReport to fail closed", tc.name)
			}
		}
	})

	t.Run("invalid harness args, invalid markdown, and non-positive median fail closed", func(t *testing.T) {
		if _, err := loadsizing.ComputeMedianOfThree([3]float64{0, 1, 2}); err == nil {
			t.Fatal("expected non-positive trial latency to fail closed")
		}
		if err := loadsizing.CheckP99RegressionBudget(0, 10); err == nil {
			t.Fatal("expected non-positive baseline P99 to fail closed")
		}
		if _, err := loadsizing.RunBoundedLoadHarness(2, 100); err == nil {
			t.Fatal("expected <3 trials to fail closed")
		}
		if _, err := loadsizing.RunBoundedLoadHarness(3, 0); err == nil {
			t.Fatal("expected 0 requests per trial to fail closed")
		}
		if err := loadsizing.ValidateMarkdownReport(filepath.Join(t.TempDir(), "missing.md")); err == nil {
			t.Fatal("expected missing markdown report to fail closed")
		}
		badMD := filepath.Join(t.TempDir(), "bad.md")
		_ = os.WriteFile(badMD, []byte("# Empty\n"), 0o600)
		if err := loadsizing.ValidateMarkdownReport(badMD); err == nil {
			t.Fatal("expected incomplete markdown report to fail closed")
		}
	})
}
