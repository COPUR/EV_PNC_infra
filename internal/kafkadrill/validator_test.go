package kafkadrill

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	return filepath.Clean(filepath.Join(wd, "..", ".."))
}

func TestGherkinFeatureExistsAndExecutableStepsPass(t *testing.T) {
	root := repoRoot(t)
	featPath := filepath.Join(root, "features", "plt", "13_kafka_kraft_durability_drills.feature")
	raw, err := os.ReadFile(featPath)
	if err != nil {
		t.Fatalf("feature file missing: %v", err)
	}
	if !strings.Contains(string(raw), "@UC-PLT-11 @PLT-FS-06 @PLT-F13") {
		t.Fatalf("feature file missing trace tags")
	}

	if errs := ValidateClusterManifest(root); len(errs) > 0 {
		t.Fatalf("cluster manifest validation failed: %v", errs)
	}
	if errs := ValidateClientProfile(root); len(errs) > 0 {
		t.Fatalf("client profile validation failed: %v", errs)
	}
	if errs := ValidateCompactedTopics(root); len(errs) > 0 {
		t.Fatalf("compacted topics validation failed: %v", errs)
	}
	if errs := ValidateAlerts(root); len(errs) > 0 {
		t.Fatalf("alerts validation failed: %v", errs)
	}
	if errs := ValidateADRs(root); len(errs) > 0 {
		t.Fatalf("ADRs validation failed: %v", errs)
	}
}

func TestSingleBrokerFailoverDrill(t *testing.T) {
	res, err := SimulateSingleBrokerFailover(3, 2)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !res.ProduceOK || !res.ConsumeOK || !res.URPAlertFired {
		t.Fatalf("drill did not satisfy continuity/URP criteria: %+v", res)
	}
	if res.InitialISR != 3 || res.DegradedISR != 2 || res.RecoveredISR != 3 {
		t.Fatalf("unexpected ISR transitions: %+v", res)
	}

	if _, err := SimulateSingleBrokerFailover(2, 2); err == nil {
		t.Fatalf("expected error for invalid rf=2 minISR=2")
	}
}

func TestValidatorsFailClosedOnMissingDir(t *testing.T) {
	empty := t.TempDir()
	if len(ValidateClusterManifest(empty)) == 0 {
		t.Fatalf("expected error on missing cluster manifest")
	}
	if len(ValidateClientProfile(empty)) == 0 {
		t.Fatalf("expected error on missing client profile")
	}
	if len(ValidateCompactedTopics(empty)) == 0 {
		t.Fatalf("expected error on missing topics")
	}
	if len(ValidateAlerts(empty)) == 0 {
		t.Fatalf("expected error on missing alerts")
	}
	if len(ValidateADRs(empty)) == 0 {
		t.Fatalf("expected error on missing ADRs")
	}
}
