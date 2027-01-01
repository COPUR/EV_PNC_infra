// Package sustainability validates X-11 / PLT-6 per-service sustainability
// proxy metrics (CPU-seconds and GB stored per 1,000 sessions), non-production
// scale-to-zero outside test windows, and SUS01-BP01 provider energy disclosures.
package sustainability

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
)

var (
	requiredCoreServices = []string{
		"ocpi-emsp",
		"hub-gateway",
		"payments",
		"invoicing",
		"planner",
		"telemetry",
		"consent-decision",
	}

	requiredDisclosures = []string{
		"annual_pue",
		"renewable_energy_share_pct",
		"grid_carbon_intensity_gco2e_per_kwh",
		"scope2_and_scope3_customer_emissions_report",
	}

	requiredRunbookMarkers = []string{
		"PLT-6",
		"X-11",
		"UC-PLT-16",
		"SUS01-BP01",
		"annual_pue",
		"renewable_energy_share_pct",
		"grid_carbon_intensity_gco2e_per_kwh",
		"scope2_and_scope3_customer_emissions_report",
		"preprod-idle-scale-to-zero",
	}
)

// ServiceDashboardSpec defines per-service proxy metric panels and budgets.
type ServiceDashboardSpec struct {
	Service                    string  `json:"service"`
	CPUMetricPanel             string  `json:"cpu_metric_panel"`
	StorageMetricPanel         string  `json:"storage_metric_panel"`
	MaxCPUSecondsPer1kSessions float64 `json:"max_cpu_seconds_per_1k_sessions"`
	MaxGBStoredPer1kSessions   float64 `json:"max_gb_stored_per_1k_sessions"`
}

// EnvironmentScaleRule defines test-window active vs idle replica targets.
type EnvironmentScaleRule struct {
	Environment             string `json:"environment"`
	ScaleToZeroEnabled      bool   `json:"scale_to_zero_enabled"`
	ActiveReplicas          int    `json:"active_replicas"`
	IdleReplicas            int    `json:"idle_replicas"`
	TestWindowWeekdays      []int  `json:"test_window_weekdays"`
	TestWindowStartHourUTC3 int    `json:"test_window_start_hour_utc3"`
	TestWindowEndHourUTC3   int    `json:"test_window_end_hour_utc3"`
	CronJobName             string `json:"cronjob_name"`
}

// ProviderSelectionSpec captures SUS01-BP01 provider energy data criteria.
type ProviderSelectionSpec struct {
	PracticeID          string   `json:"practice_id"`
	RequiredDisclosures []string `json:"required_disclosures"`
}

// Policy represents the complete X-11 sustainability configuration.
type Policy struct {
	CardID            string                 `json:"card_id"`
	ControlID         string                 `json:"control_id"`
	UseCaseID         string                 `json:"use_case_id"`
	FeatureID         string                 `json:"feature_id"`
	WorkflowID        string                 `json:"workflow_id"`
	DashboardUID      string                 `json:"dashboard_uid"`
	Services          []ServiceDashboardSpec `json:"services"`
	Environments      []EnvironmentScaleRule `json:"environments"`
	ProviderSelection ProviderSelectionSpec  `json:"provider_selection"`
}

// ProxyMetrics holds normalized sustainability proxy metrics per 1,000 sessions.
type ProxyMetrics struct {
	CPUSecondsPer1kSessions float64
	GBStoredPer1kSessions   float64
}

// ReplicaDecision describes the evaluated replica target for an environment.
type ReplicaDecision struct {
	Environment     string
	DesiredReplicas int
	Reason          string
}

// LoadPolicy strictly decodes the X-11 sustainability JSON policy.
func LoadPolicy(path string) (Policy, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return Policy{}, fmt.Errorf("read X-11 policy %s: %w", path, err)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var p Policy
	if err := dec.Decode(&p); err != nil {
		return Policy{}, fmt.Errorf("decode X-11 policy %s: %w", path, err)
	}
	return p, nil
}

// ValidatePolicy enforces X-11 per-service panels, preprod idle-to-zero, prod safety, and SUS01-BP01.
func ValidatePolicy(p Policy) error {
	if p.CardID != "PLT-6" || p.ControlID != "X-11" || p.UseCaseID != "UC-PLT-16" || p.FeatureID != "PLT-F18" {
		return fmt.Errorf("invalid X-11 traceability metadata: card=%q control=%q uc=%q feat=%q",
			p.CardID, p.ControlID, p.UseCaseID, p.FeatureID)
	}
	if p.DashboardUID == "" || !strings.HasPrefix(p.WorkflowID, "/plt/sustainability-metrics/") {
		return fmt.Errorf("missing dashboard_uid or workflow_id")
	}

	seenSvc := map[string]bool{}
	for _, svc := range p.Services {
		if svc.Service == "" || seenSvc[svc.Service] {
			return fmt.Errorf("empty or duplicate service %q", svc.Service)
		}
		seenSvc[svc.Service] = true
		if !strings.Contains(svc.CPUMetricPanel, "cpu_seconds_per_1k_sessions") ||
			!strings.Contains(svc.StorageMetricPanel, "gb_stored_per_1k_sessions") {
			return fmt.Errorf("service %s missing CPU or GB per-1k-sessions panel expression", svc.Service)
		}
		if svc.MaxCPUSecondsPer1kSessions <= 0 || svc.MaxGBStoredPer1kSessions <= 0 {
			return fmt.Errorf("service %s proxy budgets must be positive", svc.Service)
		}
	}
	for _, reqSvc := range requiredCoreServices {
		if !seenSvc[reqSvc] {
			return fmt.Errorf("policy missing required core service %q", reqSvc)
		}
	}

	seenEnv := map[string]EnvironmentScaleRule{}
	for _, e := range p.Environments {
		seenEnv[e.Environment] = e
		if e.ScaleToZeroEnabled {
			if e.IdleReplicas != 0 || e.ActiveReplicas < 1 || e.CronJobName == "" {
				return fmt.Errorf("scale-to-zero environment %s must have idle_replicas=0, active_replicas>=1, and cronjob_name", e.Environment)
			}
			if e.TestWindowStartHourUTC3 < 0 || e.TestWindowEndHourUTC3 > 24 || e.TestWindowStartHourUTC3 >= e.TestWindowEndHourUTC3 {
				return fmt.Errorf("environment %s has invalid test window hours", e.Environment)
			}
		}
	}
	preprod, okPre := seenEnv["preprod"]
	if !okPre || !preprod.ScaleToZeroEnabled || preprod.IdleReplicas != 0 {
		return fmt.Errorf("preprod must be present with scale_to_zero_enabled=true and idle_replicas=0")
	}
	prod, okProd := seenEnv["prod"]
	if !okProd || prod.ScaleToZeroEnabled || prod.IdleReplicas < 2 || prod.ActiveReplicas < 2 {
		return fmt.Errorf("prod must disable scale-to-zero and maintain >=2 replicas")
	}

	if p.ProviderSelection.PracticeID != "SUS01-BP01" {
		return fmt.Errorf("provider_selection.practice_id must be SUS01-BP01, got %q", p.ProviderSelection.PracticeID)
	}
	for _, reqDisc := range requiredDisclosures {
		if !slices.Contains(p.ProviderSelection.RequiredDisclosures, reqDisc) {
			return fmt.Errorf("provider_selection missing required disclosure %q", reqDisc)
		}
	}
	return nil
}

// ComputeProxyMetrics normalizes CPU-seconds and stored GB per 1,000 sessions.
func ComputeProxyMetrics(cpuSeconds, gbStored float64, sessions int64) (ProxyMetrics, error) {
	if cpuSeconds < 0 || gbStored < 0 {
		return ProxyMetrics{}, fmt.Errorf("cpuSeconds and gbStored must be non-negative")
	}
	if sessions <= 0 {
		return ProxyMetrics{}, fmt.Errorf("sessions must be positive, got %d", sessions)
	}
	factor := 1000.0 / float64(sessions)
	return ProxyMetrics{
		CPUSecondsPer1kSessions: cpuSeconds * factor,
		GBStoredPer1kSessions:   gbStored * factor,
	}, nil
}

// EvaluateReplicaTarget computes desired replicas for an environment at (weekday 1=Mon..7=Sun, hourUTC3 0..23).
func EvaluateReplicaTarget(p Policy, environment string, isoWeekday, hourUTC3 int, testOverride bool) (ReplicaDecision, error) {
	if isoWeekday < 1 || isoWeekday > 7 {
		return ReplicaDecision{}, fmt.Errorf("isoWeekday out of range 1..7: %d", isoWeekday)
	}
	if hourUTC3 < 0 || hourUTC3 > 23 {
		return ReplicaDecision{}, fmt.Errorf("hourUTC3 out of range 0..23: %d", hourUTC3)
	}
	var rule *EnvironmentScaleRule
	for i := range p.Environments {
		if p.Environments[i].Environment == environment {
			rule = &p.Environments[i]
			break
		}
	}
	if rule == nil {
		return ReplicaDecision{}, fmt.Errorf("unknown environment %q", environment)
	}
	if !rule.ScaleToZeroEnabled {
		return ReplicaDecision{
			Environment:     environment,
			DesiredReplicas: rule.ActiveReplicas,
			Reason:          "production_always_on",
		}, nil
	}
	if testOverride {
		return ReplicaDecision{
			Environment:     environment,
			DesiredReplicas: rule.ActiveReplicas,
			Reason:          "test_window_override",
		}, nil
	}
	inDay := slices.Contains(rule.TestWindowWeekdays, isoWeekday)
	inHour := hourUTC3 >= rule.TestWindowStartHourUTC3 && hourUTC3 < rule.TestWindowEndHourUTC3
	if inDay && inHour {
		return ReplicaDecision{
			Environment:     environment,
			DesiredReplicas: rule.ActiveReplicas,
			Reason:          "active_test_window",
		}, nil
	}
	return ReplicaDecision{
		Environment:     environment,
		DesiredReplicas: rule.IdleReplicas,
		Reason:          "idle_scale_to_zero",
	}, nil
}

// ValidatePrometheusRules checks that Prometheus recording and idle-leak rules exist for X-11.
func ValidatePrometheusRules(path string, p Policy) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read Prometheus rules %s: %w", path, err)
	}
	text := string(raw)
	for _, token := range []string{
		"evpnc:service_cpu_seconds_per_1k_sessions:rate24h",
		"evpnc:service_gb_stored_per_1k_sessions:avg24h",
		"EVPnCNonProdIdlePodLeakOutsideTestWindow",
		p.CardID,
		p.ControlID,
	} {
		if !strings.Contains(text, token) {
			return fmt.Errorf("Prometheus rules missing required token %q", token)
		}
	}
	return nil
}

// ValidateProviderSelectionRunbook checks SUS01-BP01 provider energy data criteria in the runbook.
func ValidateProviderSelectionRunbook(path string) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read provider selection runbook %s: %w", path, err)
	}
	text := string(raw)
	for _, marker := range requiredRunbookMarkers {
		if !strings.Contains(text, marker) {
			return fmt.Errorf("runbook missing required X-11 / SUS01-BP01 marker %q", marker)
		}
	}
	return nil
}
