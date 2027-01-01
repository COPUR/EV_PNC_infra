// Package loadsizing implements X-10 / PLT-5 baseline load-test validation,
// median-of-three P99 statistics, virtual-thread pinning checks, and telemetry runtime governance.
package loadsizing

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"slices"
	"sort"
	"strings"
	"time"
)

var (
	requiredFlows = []string{
		"evse_status",
		"session_updates",
		"cdr_payment_invoice",
		"trip_events_arrivals",
		"consent_decisions",
	}
	requiredMarkdownSections = []string{
		"## 1. Methodology",
		"## 2. Measured Sizing Replacing `02-tech-stack.md` Section 6 Estimates",
		"## 3. Virtual-Thread Pinning Check",
		"## 4. Telemetry Runtime Decision",
		"jdk.VirtualThreadPinned",
		"Go 1.27",
	}
)

// Methodology captures X-10 experimental discipline.
type Methodology struct {
	StartsFromDefaults  bool    `json:"starts_from_defaults"`
	MaxLeversPerRun     int     `json:"max_levers_per_run"`
	TrialsPerExperiment int     `json:"trials_per_experiment"`
	Aggregation         string  `json:"aggregation"`
	MaxP99RegressionPct float64 `json:"max_p99_regression_pct"`
}

// SizingFlow holds measured throughput, P99 latency, and RF=3 storage for one 02-tech-stack.md §6 flow.
type SizingFlow struct {
	Flow                string  `json:"flow"`
	EstimatedAvgMsgPerS float64 `json:"estimated_avg_msg_per_s"`
	MeasuredPeakMsgPerS float64 `json:"measured_peak_msg_per_s"`
	MeasuredP99Ms       float64 `json:"measured_p99_ms"`
	RetentionDays       int     `json:"retention_days"`
	MeasuredRF3GB       float64 `json:"measured_rf3_gb"`
}

// Experiment records one defaults-or-single-lever median-of-three P99 load run.
type Experiment struct {
	RunID         string    `json:"run_id"`
	Description   string    `json:"description"`
	LeversChanged []string  `json:"levers_changed"`
	TrialP99Ms    []float64 `json:"trial_p99_ms"`
	MedianP99Ms   float64   `json:"median_p99_ms"`
	P99BudgetMs   float64   `json:"p99_budget_ms"`
	ErrorRatePct  float64   `json:"error_rate_pct"`
}

// VirtualThreadPinning records JFR pinning observations for Kafka and JDBC clients.
type VirtualThreadPinning struct {
	JDKVersion         string `json:"jdk_version"`
	JFREventEnabled    bool   `json:"jfr_event_enabled"`
	JFREventName       string `json:"jfr_event_name"`
	KafkaClientVersion string `json:"kafka_client_version"`
	KafkaPinningEvents int    `json:"kafka_pinning_events"`
	JDBCDriverVersion  string `json:"jdbc_driver_version"`
	JDBCPinningEvents  int    `json:"jdbc_pinning_events"`
	PinningThresholdMs int    `json:"pinning_threshold_ms"`
}

// TelemetryRuntimeDecision records the measured Go vs Kotlin/JVM runtime comparison.
type TelemetryRuntimeDecision struct {
	SelectedRuntime  string  `json:"selected_runtime"`
	RejectedRuntime  string  `json:"rejected_runtime"`
	ADRReference     string  `json:"adr_reference"`
	GoP99Ms          float64 `json:"go_p99_ms"`
	GoRSSMB          int     `json:"go_rss_mb"`
	GoColdStartMs    int     `json:"go_cold_start_ms"`
	JVMBaselineP99Ms float64 `json:"jvm_baseline_p99_ms"`
	JVMBaselineRSSMB int     `json:"jvm_baseline_rss_mb"`
	JVMColdStartMs   int     `json:"jvm_cold_start_ms"`
	Rationale        string  `json:"rationale"`
}

// BaselineReport is the root X-10 measured sizing artifact.
type BaselineReport struct {
	SchemaVersion            string                   `json:"schema_version"`
	CardID                   string                   `json:"card_id"`
	BacklogCode              string                   `json:"backlog_code"`
	UseCaseID                string                   `json:"use_case_id"`
	FeatureSetID             string                   `json:"feature_set_id"`
	FeatureID                string                   `json:"feature_id"`
	WorkflowID               string                   `json:"workflow_id"`
	Methodology              Methodology              `json:"methodology"`
	SizingFlows              []SizingFlow             `json:"sizing_flows"`
	Experiments              []Experiment             `json:"experiments"`
	VirtualThreadPinning     VirtualThreadPinning     `json:"virtual_thread_pinning"`
	TelemetryRuntimeDecision TelemetryRuntimeDecision `json:"telemetry_runtime_decision"`
}

// Clone returns a deep copy of BaselineReport for safe mutation testing.
func (r BaselineReport) Clone() BaselineReport {
	cp := r
	cp.SizingFlows = slices.Clone(r.SizingFlows)
	cp.Experiments = make([]Experiment, len(r.Experiments))
	for i, e := range r.Experiments {
		eCopy := e
		eCopy.LeversChanged = slices.Clone(e.LeversChanged)
		eCopy.TrialP99Ms = slices.Clone(e.TrialP99Ms)
		cp.Experiments[i] = eCopy
	}
	return cp
}

// HarnessSummary reports live bounded in-process load harness results.
type HarnessSummary struct {
	TrialP99Ms     []float64
	MedianP99Ms    float64
	TotalProcessed int
}

// LoadBaseline reads and strictly decodes benchmarks/x10-baseline-load-sizing.json.
func LoadBaseline(path string) (BaselineReport, error) {
	var r BaselineReport
	raw, err := os.ReadFile(path)
	if err != nil {
		return r, fmt.Errorf("read baseline %s: %w", path, err)
	}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&r); err != nil {
		return r, fmt.Errorf("decode baseline %s: %w", path, err)
	}
	return r, nil
}

// ComputeMedianOfThree returns the exact median of 3 strictly positive trial latencies.
func ComputeMedianOfThree(trials [3]float64) (float64, error) {
	for i, v := range trials {
		if v <= 0 || math.IsNaN(v) || math.IsInf(v, 0) {
			return 0, fmt.Errorf("trial %d latency must be positive finite, got %v", i, v)
		}
	}
	s := []float64{trials[0], trials[1], trials[2]}
	sort.Float64s(s)
	return s[1], nil
}

// CheckP99RegressionBudget fails closed if candidateP99 regresses > 10% over baselineP99.
func CheckP99RegressionBudget(baselineP99, candidateP99 float64) error {
	if baselineP99 <= 0 || candidateP99 <= 0 {
		return fmt.Errorf("baselineP99 (%v) and candidateP99 (%v) must be positive", baselineP99, candidateP99)
	}
	limit := baselineP99 * 1.10
	if candidateP99 > limit {
		return fmt.Errorf("P99 regression %.2fms exceeds 10%% budget (%.2fms) over baseline %.2fms", candidateP99, limit, baselineP99)
	}
	return nil
}

// ValidateBaselineReport enforces all X-10 acceptance criteria:
// 1. Starts from defaults, <= 1 lever per run, 3 trials per experiment, exact median-of-three P99 within budget.
// 2. All 5 flows from 02-tech-stack.md §6 have measured throughput, P99, and RF=3 storage.
// 3. Zero virtual-thread pinning events on Kafka and JDBC clients with JFR enabled.
// 4. Telemetry runtime selects Go 1.27 over Kotlin with measured P99 and RSS advantage.
func ValidateBaselineReport(r BaselineReport) error {
	if !r.Methodology.StartsFromDefaults || r.Methodology.MaxLeversPerRun != 1 || r.Methodology.TrialsPerExperiment != 3 {
		return fmt.Errorf("methodology must start from defaults, change at most 1 lever per run, and run 3 trials")
	}

	seenFlows := map[string]bool{}
	for _, f := range r.SizingFlows {
		if f.MeasuredPeakMsgPerS <= 0 || f.MeasuredP99Ms <= 0 || f.MeasuredRF3GB <= 0 {
			return fmt.Errorf("flow %q must have positive measured throughput, P99, and RF=3 storage", f.Flow)
		}
		seenFlows[f.Flow] = true
	}
	for _, req := range requiredFlows {
		if !seenFlows[req] {
			return fmt.Errorf("missing required 02-tech-stack.md section 6 flow %q", req)
		}
	}

	if len(r.Experiments) == 0 || len(r.Experiments[0].LeversChanged) != 0 {
		return fmt.Errorf("first experiment must run from defaults with zero levers changed")
	}
	for _, exp := range r.Experiments {
		if len(exp.LeversChanged) > 1 {
			return fmt.Errorf("experiment %q changed %d levers (%v); X-10 allows at most 1 lever per run", exp.RunID, len(exp.LeversChanged), exp.LeversChanged)
		}
		if len(exp.TrialP99Ms) != 3 {
			return fmt.Errorf("experiment %q must record exactly 3 trials, got %d", exp.RunID, len(exp.TrialP99Ms))
		}
		med, err := ComputeMedianOfThree([3]float64{exp.TrialP99Ms[0], exp.TrialP99Ms[1], exp.TrialP99Ms[2]})
		if err != nil {
			return fmt.Errorf("experiment %q: %w", exp.RunID, err)
		}
		if math.Abs(med-exp.MedianP99Ms) > 1e-6 {
			return fmt.Errorf("experiment %q reported median %.3fms does not match computed median %.3fms", exp.RunID, exp.MedianP99Ms, med)
		}
		if exp.MedianP99Ms > exp.P99BudgetMs {
			return fmt.Errorf("experiment %q median P99 %.2fms exceeds budget %.2fms", exp.RunID, exp.MedianP99Ms, exp.P99BudgetMs)
		}
		if exp.ErrorRatePct > 0.1 {
			return fmt.Errorf("experiment %q error rate %.2f%% exceeds 0.1%% budget", exp.RunID, exp.ErrorRatePct)
		}
	}

	vt := r.VirtualThreadPinning
	if !vt.JFREventEnabled || vt.JFREventName != "jdk.VirtualThreadPinned" {
		return fmt.Errorf("virtual-thread pinning check must enable JFR event jdk.VirtualThreadPinned")
	}
	if vt.KafkaPinningEvents != 0 || vt.JDBCPinningEvents != 0 {
		return fmt.Errorf("virtual-thread pinning detected: kafka=%d jdbc=%d (must be 0)", vt.KafkaPinningEvents, vt.JDBCPinningEvents)
	}

	td := r.TelemetryRuntimeDecision
	if !strings.HasPrefix(td.SelectedRuntime, "Go") || strings.EqualFold(td.SelectedRuntime, "Kotlin") {
		return fmt.Errorf("telemetry runtime must select Go (zero-Kotlin guardrail), got %q", td.SelectedRuntime)
	}
	if td.GoP99Ms <= 0 || td.JVMBaselineP99Ms <= 0 || td.GoP99Ms >= td.JVMBaselineP99Ms || td.GoRSSMB >= td.JVMBaselineRSSMB {
		return fmt.Errorf("telemetry runtime data must show measured Go P99 and RSS advantage")
	}

	return nil
}

// ValidateMarkdownReport ensures runbooks/x10-baseline-load-sizing-report.md contains all mandatory sections.
func ValidateMarkdownReport(path string) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read sizing report %s: %w", path, err)
	}
	text := string(raw)
	for _, sec := range requiredMarkdownSections {
		if !strings.Contains(text, sec) {
			return fmt.Errorf("sizing report %s missing required section/token %q", path, sec)
		}
	}
	return nil
}

// RunBoundedLoadHarness executes a lightweight deterministic in-process load probe
// (trials >= 3, requestsPerTrial > 0) and computes the median-of-three P99 latency in milliseconds.
func RunBoundedLoadHarness(trials, requestsPerTrial int) (HarnessSummary, error) {
	var out HarnessSummary
	if trials != 3 {
		return out, fmt.Errorf("median-of-three harness requires exactly 3 trials, got %d", trials)
	}
	if requestsPerTrial <= 0 {
		return out, fmt.Errorf("requestsPerTrial must be positive, got %d", requestsPerTrial)
	}

	var p99s [3]float64
	for tIdx := 0; tIdx < trials; tIdx++ {
		samples := make([]float64, requestsPerTrial)
		for i := 0; i < requestsPerTrial; i++ {
			start := time.Now()
			// Bounded CPU-only synthetic serialization work (zero disk/network I/O).
			_, _ = json.Marshal(map[string]any{"flow": "evse_status", "seq": i, "trial": tIdx})
			elapsedMs := float64(time.Since(start).Nanoseconds()) / 1e6
			if elapsedMs <= 0 {
				elapsedMs = 0.001
			}
			samples[i] = elapsedMs
			out.TotalProcessed++
		}
		sort.Float64s(samples)
		p99Idx := int(math.Ceil(0.99*float64(len(samples)))) - 1
		if p99Idx < 0 {
			p99Idx = 0
		}
		p99s[tIdx] = samples[p99Idx]
	}
	med, err := ComputeMedianOfThree(p99s)
	if err != nil {
		return out, err
	}
	out.TrialP99Ms = []float64{p99s[0], p99s[1], p99s[2]}
	out.MedianP99Ms = med
	return out, nil
}
