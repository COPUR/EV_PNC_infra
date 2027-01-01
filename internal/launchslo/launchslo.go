// Package launchslo validates P6-02 / PLT-53 launch SLOs (start success, auth latency,
// payment success), multi-window burn-rate alert routing to on-call, and error-budget policy.
package launchslo

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
)

var (
	requiredSLOIDs = []string{
		"session_start_success",
		"auth_latency_p99",
		"payment_success",
	}
	requiredRunbookMarkers = []string{
		"P6-02",
		"PLT-53",
		"## 1. Launch Service Level Objectives",
		"## 2. Multi-Window Burn-Rate Alert Routing to On-Call",
		"## 3. Error Budget Policy & Release Freeze Rules",
		"session_start_success",
		"auth_latency_p99",
		"payment_success",
		"oncall-pager",
		"freeze_feature_releases",
	}
)

// Receiver defines an Alertmanager on-call routing destination.
type Receiver struct {
	Role        string `json:"role"`
	Channel     string `json:"channel"`
	PagesOnCall bool   `json:"pages_on_call"`
}

// SLO defines one 30-day rolling Service Level Objective.
type SLO struct {
	ID                 string  `json:"id"`
	Service            string  `json:"service"`
	Indicator          string  `json:"indicator"`
	TargetPct          float64 `json:"target_pct"`
	LatencyThresholdMs int     `json:"latency_threshold_ms,omitempty"`
	WindowDays         int     `json:"window_days"`
}

// AlertRule defines one multi-window burn-rate alert routed to on-call.
type AlertRule struct {
	Name              string  `json:"name"`
	SLOID             string  `json:"slo_id"`
	Severity          string  `json:"severity"`
	BurnRateThreshold float64 `json:"burn_rate_threshold"`
	ShortWindow       string  `json:"short_window"`
	LongWindow        string  `json:"long_window"`
	Receiver          string  `json:"receiver"`
	Runbook           string  `json:"runbook"`
}

// ErrorBudgetPolicy governs release freezes when SLO error budget is exhausted or fast-burning.
type ErrorBudgetPolicy struct {
	FreezeOnExhaustion                     bool    `json:"freeze_on_exhaustion"`
	FreezeOnFastBurn                       bool    `json:"freeze_on_fast_burn"`
	WarningRemainingBudgetPct              float64 `json:"warning_remaining_budget_pct"`
	AllowReliabilityAndSecurityHotfixes    bool    `json:"allow_reliability_and_security_hotfixes"`
	ResumeRequiresPostmortemAndBudgetRecov bool    `json:"resume_requires_postmortem_and_budget_recovery"`
}

// Policy represents observability/p6-02-launch-slos-alerting.json.
type Policy struct {
	SchemaVersion     string              `json:"schema_version"`
	CardID            string              `json:"card_id"`
	BacklogCode       string              `json:"backlog_code"`
	UseCaseID         string              `json:"use_case_id"`
	FeatureSetID      string              `json:"feature_set_id"`
	FeatureID         string              `json:"feature_id"`
	WorkflowID        string              `json:"workflow_id"`
	WindowDays        int                 `json:"window_days"`
	Receivers         map[string]Receiver `json:"receivers"`
	SLOs              []SLO               `json:"slos"`
	Alerts            []AlertRule         `json:"alerts"`
	ErrorBudgetPolicy ErrorBudgetPolicy   `json:"error_budget_policy"`
}

// Clone returns a deep copy of Policy for mutation tests.
func (p Policy) Clone() Policy {
	cp := p
	cp.Receivers = make(map[string]Receiver, len(p.Receivers))
	for k, v := range p.Receivers {
		cp.Receivers[k] = v
	}
	cp.SLOs = slices.Clone(p.SLOs)
	cp.Alerts = slices.Clone(p.Alerts)
	return cp
}

// BudgetDecision reports the release-gate action computed from observed SLI compliance.
type BudgetDecision struct {
	SLOID                  string
	RemainingBudgetPct     float64
	FeatureReleasesAllowed bool
	HotfixesAllowed        bool
	Action                 string // "normal" | "prioritize_reliability" | "freeze_feature_releases"
}

// LoadPolicy reads and strictly decodes observability/p6-02-launch-slos-alerting.json.
func LoadPolicy(path string) (Policy, error) {
	var p Policy
	raw, err := os.ReadFile(path)
	if err != nil {
		return p, fmt.Errorf("read launch SLO policy %s: %w", path, err)
	}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&p); err != nil {
		return p, fmt.Errorf("decode launch SLO policy %s: %w", path, err)
	}
	return p, nil
}

// ValidatePolicy enforces all P6-02 acceptance criteria on SLOs, on-call routing, and error budget policy.
func ValidatePolicy(p Policy) error {
	hasPagingReceiver := false
	for name, r := range p.Receivers {
		if strings.TrimSpace(r.Role) == "" || strings.TrimSpace(r.Channel) == "" {
			return fmt.Errorf("receiver %q must define non-empty role and channel", name)
		}
		if r.PagesOnCall {
			hasPagingReceiver = true
		}
	}
	if !hasPagingReceiver {
		return fmt.Errorf("at least one receiver must page on-call (pages_on_call=true)")
	}

	sloByID := map[string]SLO{}
	for _, s := range p.SLOs {
		if s.TargetPct < 90.0 || s.TargetPct >= 100.0 {
			return fmt.Errorf("SLO %q target_pct %.2f must be in [90.0, 100.0)", s.ID, s.TargetPct)
		}
		if s.WindowDays <= 0 {
			return fmt.Errorf("SLO %q window_days must be positive", s.ID)
		}
		if strings.Contains(s.ID, "latency") && s.LatencyThresholdMs <= 0 {
			return fmt.Errorf("latency SLO %q must specify positive latency_threshold_ms", s.ID)
		}
		sloByID[s.ID] = s
	}
	for _, reqID := range requiredSLOIDs {
		if _, ok := sloByID[reqID]; !ok {
			return fmt.Errorf("missing required launch SLO %q", reqID)
		}
	}

	pagedSLOs := map[string]bool{}
	for _, a := range p.Alerts {
		if _, ok := sloByID[a.SLOID]; !ok {
			return fmt.Errorf("alert %q references unknown slo_id %q", a.Name, a.SLOID)
		}
		rcv, ok := p.Receivers[a.Receiver]
		if !ok {
			return fmt.Errorf("alert %q routes to unknown receiver %q", a.Name, a.Receiver)
		}
		if strings.TrimSpace(a.Runbook) == "" {
			return fmt.Errorf("alert %q must include a runbook reference", a.Name)
		}
		if a.BurnRateThreshold <= 0 {
			return fmt.Errorf("alert %q burn_rate_threshold must be positive", a.Name)
		}
		if a.Severity == "critical" {
			if !rcv.PagesOnCall {
				return fmt.Errorf("critical alert %q must route to a receiver with pages_on_call=true", a.Name)
			}
			pagedSLOs[a.SLOID] = true
		}
	}
	for _, reqID := range requiredSLOIDs {
		if !pagedSLOs[reqID] {
			return fmt.Errorf("SLO %q lacks a critical alert paging on-call", reqID)
		}
	}

	eb := p.ErrorBudgetPolicy
	if !eb.FreezeOnExhaustion || !eb.FreezeOnFastBurn || !eb.AllowReliabilityAndSecurityHotfixes {
		return fmt.Errorf("error_budget_policy must freeze feature releases on exhaustion/fast-burn while permitting reliability/security hotfixes")
	}
	return nil
}

// ValidatePrometheusRules cross-checks observability/p6-02-prometheus-launch-slos.yaml against Policy.
func ValidatePrometheusRules(path string, p Policy) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read Prometheus rules %s: %w", path, err)
	}
	text := string(raw)
	if !strings.Contains(text, "kind: PrometheusRule") {
		return fmt.Errorf("%s missing kind: PrometheusRule", path)
	}
	for _, a := range p.Alerts {
		if !strings.Contains(text, "alert: "+a.Name) {
			return fmt.Errorf("%s missing declared alert %q", path, a.Name)
		}
		if !strings.Contains(text, "receiver: "+a.Receiver) {
			return fmt.Errorf("%s missing receiver label %q", path, a.Receiver)
		}
	}
	return nil
}

// ValidateErrorBudgetRunbook verifies runbooks/p6-02-error-budget-policy.md contains all required sections.
func ValidateErrorBudgetRunbook(path string) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read error-budget runbook %s: %w", path, err)
	}
	text := string(raw)
	for _, marker := range requiredRunbookMarkers {
		if !strings.Contains(text, marker) {
			return fmt.Errorf("error-budget runbook %s missing required section/token %q", path, marker)
		}
	}
	return nil
}

// EvaluateErrorBudget computes remaining error budget for sloID given observedGoodRatio in [0, 1]
// and returns the governed release gate decision.
func EvaluateErrorBudget(p Policy, sloID string, observedGoodRatio float64, fastBurnActive bool) (BudgetDecision, error) {
	var dec BudgetDecision
	if observedGoodRatio < 0 || observedGoodRatio > 1.0 {
		return dec, fmt.Errorf("observedGoodRatio %.4f must be in [0.0, 1.0]", observedGoodRatio)
	}
	var target *SLO
	for i := range p.SLOs {
		if p.SLOs[i].ID == sloID {
			target = &p.SLOs[i]
			break
		}
	}
	if target == nil {
		return dec, fmt.Errorf("unknown SLO %q", sloID)
	}

	allowedBad := (100.0 - target.TargetPct) / 100.0
	observedBad := 1.0 - observedGoodRatio
	remainingPct := ((allowedBad - observedBad) / allowedBad) * 100.0
	if remainingPct < 0 {
		remainingPct = 0
	}
	if remainingPct > 100 {
		remainingPct = 100
	}

	dec = BudgetDecision{
		SLOID:                  sloID,
		RemainingBudgetPct:     remainingPct,
		FeatureReleasesAllowed: true,
		HotfixesAllowed:        p.ErrorBudgetPolicy.AllowReliabilityAndSecurityHotfixes,
		Action:                 "normal",
	}
	if (p.ErrorBudgetPolicy.FreezeOnExhaustion && observedBad >= allowedBad) || (p.ErrorBudgetPolicy.FreezeOnFastBurn && fastBurnActive) {
		dec.FeatureReleasesAllowed = false
		dec.Action = "freeze_feature_releases"
		return dec, nil
	}
	if remainingPct <= p.ErrorBudgetPolicy.WarningRemainingBudgetPct {
		dec.Action = "prioritize_reliability"
	}
	return dec, nil
}
