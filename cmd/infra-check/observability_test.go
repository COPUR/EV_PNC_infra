package main

import (
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPLT34GherkinSpecsDeclareTraceabilityAndWorkflowPattern(t *testing.T) {
	root := filepath.Join("..", "..")
	specs := []string{
		filepath.Join(root, "features", "plt", "43_observability_baseline_kvkk.feature"),
		filepath.Join(root, "features", "backlog", "plt_34.feature"),
	}
	for _, spec := range specs {
		data, err := os.ReadFile(spec)
		if err != nil {
			t.Fatalf("missing Gherkin spec %s: %v", spec, err)
		}
		text := string(data)
		for _, tok := range []string{
			"@PLT-34",
			"@UC-PLT-35",
			"@PLT-FS-06",
			"@PLT-F43",
			"KVKK",
			"/plt/observability-baseline/evpnc-platform-infra/mvp-1/otel-prometheus-kvkk-logs/v01/verify-observability-stack",
		} {
			if !strings.Contains(text, tok) {
				t.Fatalf("spec %s missing expected token %q", spec, tok)
			}
		}
	}
	if got := observabilityWorkflowIDPattern(); got != "/plt/observability-baseline/evpnc-platform-infra/mvp-1/otel-prometheus-kvkk-logs/v01/verify-observability-stack" {
		t.Fatalf("unexpected workflow pattern: %s", got)
	}
}

func TestObservabilityBaselineValidOnRepo(t *testing.T) {
	root := filepath.Join("..", "..")
	if errs := validateObservabilityBaseline(root); len(errs) != 0 {
		t.Fatalf("expected 0 observability errors, got: %v", errs)
	}
	// Deterministic idempotency check
	if errs := validateObservabilityBaseline(root); len(errs) != 0 {
		t.Fatalf("expected identical 0 errors on replay, got: %v", errs)
	}
}

func TestObservabilityBaselineFailsClosedOnViolations(t *testing.T) {
	// 1. Empty directory fails closed on every missing artifact
	emptyErrs := validateObservabilityBaseline(t.TempDir())
	if len(emptyErrs) < 5 {
		t.Fatalf("expected >= 5 errors on empty dir, got %d: %v", len(emptyErrs), emptyErrs)
	}

	// 2. Planted violations: wildcard bind in OTel, invalid JSON in Grafana, KVKK cross-border enabled
	tmp := t.TempDir()
	obsDir := filepath.Join(tmp, "observability")
	dashDir := filepath.Join(obsDir, "grafana", "dashboards")
	if err := os.MkdirAll(dashDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	_ = os.WriteFile(filepath.Join(obsDir, "otel-collector-config.yaml"), []byte("endpoint: 0.0.0.0:4317\n"), 0o644)
	_ = os.WriteFile(filepath.Join(obsDir, "prometheus-scrape-config.yaml"), []byte("scrape_configs: []\n"), 0o644)
	_ = os.WriteFile(filepath.Join(obsDir, "prometheus-slo-rules.yaml"), []byte("kind: PrometheusRule\n"), 0o644)
	_ = os.WriteFile(filepath.Join(dashDir, "ev-pnc-service-overview.json"), []byte("{invalid-json"), 0o644)
	_ = os.WriteFile(filepath.Join(dashDir, "ev-pnc-ocpi-hub.json"), []byte(`{"title":"","panels":[]}`), 0o644)
	_ = os.WriteFile(
		filepath.Join(obsDir, "kvkk-log-retention-policy.yaml"),
		[]byte("cross_border_log_export_allowed: true\nallow_indefinite_retention: true\n"),
		0o644,
	)

	errs := validateObservabilityBaseline(tmp)
	joined := strings.Join(errs, "\n")
	for _, want := range []string{
		"0.0.0.0",
		"ev-pnc-service-overview.json",
		"ev-pnc-ocpi-hub.json",
		"kvkk-log-retention-policy.yaml",
		"prometheus-slo-rules.yaml",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("expected error mentioning %q, got:\n%s", want, joined)
		}
	}
}

func TestIPGuardrailAndObservabilityBranches(t *testing.T) {
	for _, tc := range []struct {
		ip      string
		allowed bool
	}{
		{"10.50.0.1", true},
		{"127.0.0.1", true},
		{"172.16.0.1", true},
		{"192.168.1.1", true},
		{"169.254.169.254", true},
		{"2001:db8::1", true},
		{"8.8.8.8", false},
	} {
		if got := isAllowedIP(netip.MustParseAddr(tc.ip)); got != tc.allowed {
			t.Fatalf("isAllowedIP(%s) = %v, want %v", tc.ip, got, tc.allowed)
		}
	}
	tmp := t.TempDir()
	_ = os.MkdirAll(filepath.Join(tmp, "envs", "dev"), 0o755)
	_ = os.WriteFile(filepath.Join(tmp, "envs", "dev", "main.tf"), []byte(`cidr = "8.8.8.8/32"`), 0o644)
	if errs := validate(tmp); !strings.Contains(strings.Join(errs, "\n"), "non-RFC1918/loopback IPv4") {
		t.Fatalf("expected non-RFC1918 error, got: %v", errs)
	}
}
