// Observability baseline validator for P1-03 / PLT-34 / UC-PLT-35:
// OpenTelemetry collector, Prometheus scrape & SLO rules, per-service Grafana dashboards,
// and KVKK-compliant log retention policy.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const obsWorkflowPattern = "/plt/observability-baseline/evpnc-platform-infra/mvp-1/otel-prometheus-kvkk-logs/v01/verify-observability-stack"

func observabilityWorkflowIDPattern() string {
	return obsWorkflowPattern
}

func checkObsFile(root, rel string, requiredTokens []string, forbiddenTokens []string) []string {
	full := filepath.Join(root, rel)
	data, err := os.ReadFile(full)
	if err != nil {
		return []string{fmt.Sprintf("missing or unreadable %s: %v", rel, err)}
	}
	text := string(data)
	var errs []string
	for _, tok := range requiredTokens {
		if !strings.Contains(text, tok) {
			errs = append(errs, fmt.Sprintf("%s: missing required token %q", rel, tok))
		}
	}
	for _, bad := range forbiddenTokens {
		if strings.Contains(text, bad) {
			errs = append(errs, fmt.Sprintf("%s: contains forbidden token %q", rel, bad))
		}
	}
	return errs
}

type grafanaDashboard struct {
	UID        string `json:"uid"`
	Title      string `json:"title"`
	Panels     []any  `json:"panels"`
	Templating struct {
		List []struct {
			Name string `json:"name"`
		} `json:"list"`
	} `json:"templating"`
}

func validateGrafanaDashboard(root, rel string) []string {
	full := filepath.Join(root, rel)
	data, err := os.ReadFile(full)
	if err != nil {
		return []string{fmt.Sprintf("missing or unreadable %s: %v", rel, err)}
	}
	var dash grafanaDashboard
	if err := json.Unmarshal(data, &dash); err != nil {
		return []string{fmt.Sprintf("%s: invalid JSON: %v", rel, err)}
	}
	var errs []string
	if strings.TrimSpace(dash.UID) == "" || strings.TrimSpace(dash.Title) == "" {
		errs = append(errs, fmt.Sprintf("%s: dashboard must declare non-empty uid and title", rel))
	}
	if len(dash.Panels) == 0 {
		errs = append(errs, fmt.Sprintf("%s: dashboard must declare >= 1 panel", rel))
	}
	hasServiceVar := false
	for _, v := range dash.Templating.List {
		if v.Name == "service" {
			hasServiceVar = true
			break
		}
	}
	if !hasServiceVar {
		errs = append(errs, fmt.Sprintf("%s: dashboard must declare per-service template variable 'service'", rel))
	}
	if !strings.Contains(string(data), "histogram_quantile") {
		errs = append(errs, fmt.Sprintf("%s: dashboard must query latency histograms via histogram_quantile", rel))
	}
	return errs
}

func validateObservabilityBaseline(root string) []string {
	var errs []string

	errs = append(errs, checkObsFile(
		root,
		filepath.Join("observability", "otel-collector-config.yaml"),
		[]string{
			"otlp:",
			"127.0.0.1:4317",
			"127.0.0.1:4318",
			"attributes/kvkk_redact",
			"tr-istanbul-1",
			"traces:",
			"metrics:",
		},
		[]string{"0.0.0.0"},
	)...)

	errs = append(errs, checkObsFile(
		root,
		filepath.Join("observability", "prometheus-scrape-config.yaml"),
		[]string{
			"kind: ServiceMonitor",
			"/actuator/prometheus",
			"ev-pnc-dev",
			"ev-pnc-prod",
		},
		[]string{"0.0.0.0"},
	)...)

	errs = append(errs, checkObsFile(
		root,
		filepath.Join("observability", "prometheus-slo-rules.yaml"),
		[]string{
			"kind: PrometheusRule",
			"ev-pnc-platform-slos",
			"histogram_quantile(0.95",
			"histogram_quantile(0.99",
			"EvPncHighErrorRate",
		},
		nil,
	)...)

	errs = append(errs, validateGrafanaDashboard(
		root,
		filepath.Join("observability", "grafana", "dashboards", "ev-pnc-service-overview.json"),
	)...)
	errs = append(errs, validateGrafanaDashboard(
		root,
		filepath.Join("observability", "grafana", "dashboards", "ev-pnc-ocpi-hub.json"),
	)...)

	errs = append(errs, checkObsFile(
		root,
		filepath.Join("observability", "kvkk-log-retention-policy.yaml"),
		[]string{
			"kvkk-6698",
			"primary_region: tr-istanbul-1",
			"standby_region: tr-ankara-1",
			"cross_border_log_export_allowed: false",
			"automated_erasure_enabled: true",
			"allow_indefinite_retention: false",
			"retention: 90d",
			"retention: 730d",
			"retention: 3650d",
			"tckn",
		},
		[]string{
			"cross_border_log_export_allowed: true",
			"allow_indefinite_retention: true",
		},
	)...)

	return errs
}
