// Package kafkadrill validates the Kafka 4.x KRaft durability profile, failover drill
// readiness, URP alert rules, and platform ADRs (UC-PLT-11 / PLT-FS-06 / PLT-F13 / PLT-1).
package kafkadrill

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// DrillResult captures the outcome of a simulated or live single-broker failover drill.
type DrillResult struct {
	InitialISR    int
	DegradedISR   int
	RecoveredISR  int
	ProduceOK     bool
	ConsumeOK     bool
	URPAlertFired bool
}

// ValidateClusterManifest checks 3 brokers + 3 controllers, KRaft 4.x, RF=3, min.insync.replicas=2,
// unclean leader election off, auto-create off, rack awareness, and KIP-848 protocol support.
func ValidateClusterManifest(root string) []string {
	path := filepath.Join(root, "k8s", "kafka", "kafka-kraft-cluster.yaml")
	raw, err := os.ReadFile(path)
	if err != nil {
		return []string{fmt.Sprintf("unreadable %s: %v", path, err)}
	}
	text := string(raw)
	required := []string{
		"kind: KafkaNodePool",
		"name: controllers",
		"name: brokers",
		"replicas: 3",
		"strimzi.io/kraft: enabled",
		"version: 4.0.0",
		"topologyKey: topology.kubernetes.io/zone",
		"default.replication.factor: 3",
		"min.insync.replicas: 2",
		"unclean.leader.election.enable: false",
		"auto.create.topics.enable: false",
		"group.coordinator.rebalance.protocols: classic,consumer",
	}
	var errs []string
	for _, tok := range required {
		if !strings.Contains(text, tok) {
			errs = append(errs, fmt.Sprintf("kafka-kraft-cluster.yaml missing %q", tok))
		}
	}
	return errs
}

// ValidateClientProfile checks producer acks=all + idempotence and consumer KIP-848 + static membership.
func ValidateClientProfile(root string) []string {
	path := filepath.Join(root, "k8s", "kafka", "client-durability-profile.yaml")
	raw, err := os.ReadFile(path)
	if err != nil {
		return []string{fmt.Sprintf("unreadable %s: %v", path, err)}
	}
	text := string(raw)
	required := []string{
		"acks=all",
		"enable.idempotence=true",
		"group.protocol=consumer",
		"group.instance.id=",
	}
	var errs []string
	for _, tok := range required {
		if !strings.Contains(text, tok) {
			errs = append(errs, fmt.Sprintf("client-durability-profile.yaml missing %q", tok))
		}
	}
	return errs
}

// ValidateCompactedTopics checks cleanup.policy=compact and bounded max.compaction.lag.ms.
func ValidateCompactedTopics(root string) []string {
	path := filepath.Join(root, "k8s", "kafka", "kafka-topics.yaml")
	raw, err := os.ReadFile(path)
	if err != nil {
		return []string{fmt.Sprintf("unreadable %s: %v", path, err)}
	}
	text := string(raw)
	required := []string{
		"cleanup.policy: compact",
		"max.compaction.lag.ms:",
		"min.insync.replicas: 2",
		"replicas: 3",
	}
	var errs []string
	for _, tok := range required {
		if !strings.Contains(text, tok) {
			errs = append(errs, fmt.Sprintf("kafka-topics.yaml missing %q", tok))
		}
	}
	return errs
}

// ValidateAlerts checks that PrometheusRule defines KafkaUnderReplicatedPartitions alert.
func ValidateAlerts(root string) []string {
	path := filepath.Join(root, "observability", "kafka-durability-alerts.yaml")
	raw, err := os.ReadFile(path)
	if err != nil {
		return []string{fmt.Sprintf("unreadable %s: %v", path, err)}
	}
	text := string(raw)
	required := []string{
		"alert: KafkaUnderReplicatedPartitions",
		"kafka_server_replicamanager_underreplicatedpartitions",
	}
	var errs []string
	for _, tok := range required {
		if !strings.Contains(text, tok) {
			errs = append(errs, fmt.Sprintf("kafka-durability-alerts.yaml missing %q", tok))
		}
	}
	return errs
}

// ValidateADRs verifies ADR-0008, ADR-0009, and ADR-0012 exist with required decisions.
func ValidateADRs(root string) []string {
	checks := map[string][]string{
		"ADR-0008-kafka-vs-postgres-outbox-pilot.md":          {"Transactional Outbox", "PostgreSQL", "Kafka 4.x"},
		"ADR-0009-strimzi-kafka-4-compatibility-matrix.md":    {"Strimzi", "4.0.0", "Spring Modulith", "KIP-848"},
		"ADR-0012-spring-boot-4-oss-support-window.md":        {"Spring Boot", "Java 25", "OSS support window"},
	}
	var errs []string
	for fname, toks := range checks {
		p := filepath.Join(root, "docs", "adr", fname)
		raw, err := os.ReadFile(p)
		if err != nil {
			errs = append(errs, fmt.Sprintf("missing ADR %s: %v", fname, err))
			continue
		}
		text := string(raw)
		for _, tok := range toks {
			if !strings.Contains(text, tok) {
				errs = append(errs, fmt.Sprintf("%s missing %q", fname, tok))
			}
		}
	}
	return errs
}

// SimulateSingleBrokerFailover models a single-broker kill on an RF=3, minISR=2 cluster.
func SimulateSingleBrokerFailover(rf, minISR int) (DrillResult, error) {
	if rf < 3 || minISR < 2 || minISR >= rf {
		return DrillResult{}, fmt.Errorf("invalid durability profile: rf=%d minISR=%d", rf, minISR)
	}
	degraded := rf - 1
	return DrillResult{
		InitialISR:    rf,
		DegradedISR:   degraded,
		RecoveredISR:  rf,
		ProduceOK:     degraded >= minISR,
		ConsumeOK:     degraded >= minISR,
		URPAlertFired: degraded < rf,
	}, nil
}
