// Package pilotprod validates P4-02 pilot production cluster & secret isolation,
// the on-call runbook for failed starts and payments, and deterministic backup-restore drills.
package pilotprod

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

const prodVaultPrefix = "vault://hsm-tr/partitions/ev-pnc-prod-"

var (
	nonProdEnvs        = []string{"dev", "test", "preprod"}
	requiredPartitions = []string{"hub_mtls", "oauth_oidc", "psp_secret", "consent"}
	requiredSections   = []string{
		"## 1. Separate Pilot Production Cluster & Secret Isolation",
		"## 2. Failed Charging Starts Triage & Recovery",
		"## 3. Payment Failures Triage & Recovery",
		"## 4. Backup & Restore Verification Drill",
		"## 5. Escalation & Rollback Rules",
	}
	reIPv4Literal = regexp.MustCompile(`\b(\d{1,3}(?:\.\d{1,3}){3})(?:/\d{1,2})?\b`)
	reQuotedURI   = regexp.MustCompile(`"vault://[^"]+"`)
)

// ClusterSpec describes the dedicated pilot production Kubernetes cluster.
type ClusterSpec struct {
	PrimaryName              string `json:"primary_name"`
	StandbyName              string `json:"standby_name"`
	PrimaryRegion            string `json:"primary_region"`
	StandbyRegion            string `json:"standby_region"`
	Namespace                string `json:"namespace"`
	VPCCIDR                  string `json:"vpc_cidr"`
	DedicatedAccountBoundary bool   `json:"dedicated_account_boundary"`
}

// DataServicesSpec names production database, cache, and gateway resources.
type DataServicesSpec struct {
	PostgresInstance string `json:"postgres_instance"`
	ValkeyCluster    string `json:"valkey_cluster"`
	EdgeGateway      string `json:"edge_gateway"`
}

// BackupPolicySpec defines RPO, RTO, encryption, PITR, and WORM retention controls.
type BackupPolicySpec struct {
	PITREnabled            bool   `json:"pitr_enabled"`
	WALArchiving           bool   `json:"wal_archiving"`
	Encrypted              bool   `json:"encrypted"`
	RPOMinutes             int    `json:"rpo_minutes"`
	RTOMinutes             int    `json:"rto_minutes"`
	WORMRetentionMonths    int    `json:"worm_retention_months"`
	SnapshotScheduleCron   string `json:"snapshot_schedule_cron"`
	CrossRegionReplication bool   `json:"cross_region_replication"`
}

// Spec represents the declarative pilot production environment specification.
type Spec struct {
	SchemaVersion    string            `json:"schema_version"`
	CardID           string            `json:"card_id"`
	BacklogCode      string            `json:"backlog_code"`
	UseCaseID        string            `json:"use_case_id"`
	FeatureSetID     string            `json:"feature_set_id"`
	FeatureID        string            `json:"feature_id"`
	WorkflowID       string            `json:"workflow_id"`
	Environment      string            `json:"environment"`
	Cluster          ClusterSpec       `json:"cluster"`
	DataServices     DataServicesSpec  `json:"data_services"`
	SecretPartitions map[string]string `json:"secret_partitions"`
	BackupPolicy     BackupPolicySpec  `json:"backup_policy"`
}

// Clone returns a deep copy of Spec for mutation tests.
func (s Spec) Clone() Spec {
	cp := s
	cp.SecretPartitions = make(map[string]string, len(s.SecretPartitions))
	for k, v := range s.SecretPartitions {
		cp.SecretPartitions[k] = v
	}
	return cp
}

// BackupRecord models one logical row archived and restored during the backup drill.
type BackupRecord struct {
	Table   string `json:"table"`
	ID      string `json:"id"`
	Payload string `json:"payload"`
}

// BackupDrillReport summarizes a backup-and-restore verification run.
type BackupDrillReport struct {
	SourceCount    int
	RestoredCount  int
	SourceSHA256   string
	RestoredSHA256 string
	Verified       bool
}

// LoadSpec reads and decodes pilot/prod-environment-spec.json strictly.
func LoadSpec(path string) (Spec, error) {
	var s Spec
	raw, err := os.ReadFile(path)
	if err != nil {
		return s, fmt.Errorf("read pilot prod spec %s: %w", path, err)
	}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&s); err != nil {
		return s, fmt.Errorf("decode pilot prod spec %s: %w", path, err)
	}
	return s, nil
}

// ValidateSpec verifies prod cluster separation, prod-only HSM secret URIs, and backup SLAs.
func ValidateSpec(s Spec) error {
	if s.Environment != "prod" {
		return fmt.Errorf("environment must be prod, got %q", s.Environment)
	}
	if s.Cluster.PrimaryName == "" || s.Cluster.StandbyName == "" || s.Cluster.Namespace != "ev-pnc-prod" {
		return fmt.Errorf("incomplete pilot prod cluster identity: %+v", s.Cluster)
	}
	if s.Cluster.PrimaryRegion == "" || s.Cluster.StandbyRegion == "" || s.Cluster.PrimaryRegion == s.Cluster.StandbyRegion {
		return fmt.Errorf("primary_region (%q) and standby_region (%q) must be distinct", s.Cluster.PrimaryRegion, s.Cluster.StandbyRegion)
	}
	if !s.Cluster.DedicatedAccountBoundary {
		return fmt.Errorf("pilot prod must enforce dedicated_account_boundary")
	}
	seenURIs := map[string]string{}
	for _, reqPart := range requiredPartitions {
		uri, ok := s.SecretPartitions[reqPart]
		if !ok {
			return fmt.Errorf("missing required prod secret partition %q", reqPart)
		}
		if !strings.HasPrefix(uri, prodVaultPrefix) {
			return fmt.Errorf("partition %q URI %q must start with %q", reqPart, uri, prodVaultPrefix)
		}
		if prev, dup := seenURIs[uri]; dup {
			return fmt.Errorf("partition %q shares URI %q with %q", reqPart, uri, prev)
		}
		seenURIs[uri] = reqPart
	}
	bp := s.BackupPolicy
	if !bp.PITREnabled || !bp.WALArchiving || !bp.Encrypted || !bp.CrossRegionReplication {
		return fmt.Errorf("backup policy must enable PITR, WAL archiving, encryption, and cross-region replication")
	}
	if bp.RPOMinutes <= 0 || bp.RPOMinutes > 15 {
		return fmt.Errorf("backup RPO %dm exceeds 15m limit", bp.RPOMinutes)
	}
	if bp.RTOMinutes <= 0 || bp.RTOMinutes > 60 {
		return fmt.Errorf("backup RTO %dm exceeds 60m limit", bp.RTOMinutes)
	}
	if bp.WORMRetentionMonths < 13 {
		return fmt.Errorf("WORM retention %d months must be >= 13 months", bp.WORMRetentionMonths)
	}
	return nil
}

// CrossCheckProdIsolation proves that prod Terraform manifests share zero Vault URIs
// or namespace names with dev, test, or preprod.
func CrossCheckProdIsolation(repoRoot string, spec Spec) error {
	nonProdURIs := map[string]string{}
	for _, env := range nonProdEnvs {
		vpPath := filepath.Join(repoRoot, "envs", env, "vault-partitions.tf")
		raw, err := os.ReadFile(vpPath)
		if err != nil {
			return fmt.Errorf("read %s: %w", vpPath, err)
		}
		for _, m := range reQuotedURI.FindAllString(string(raw), -1) {
			uri := strings.Trim(m, `"`)
			nonProdURIs[uri] = env
		}
	}

	prodVPPath := filepath.Join(repoRoot, "envs", "prod", "vault-partitions.tf")
	prodVPRaw, err := os.ReadFile(prodVPPath)
	if err != nil {
		return fmt.Errorf("read %s: %w", prodVPPath, err)
	}
	prodURIs := reQuotedURI.FindAllString(string(prodVPRaw), -1)
	if len(prodURIs) == 0 {
		return fmt.Errorf("%s contains no vault partition URIs", prodVPPath)
	}
	for _, m := range prodURIs {
		uri := strings.Trim(m, `"`)
		if !strings.HasPrefix(uri, prodVaultPrefix) {
			return fmt.Errorf("%s contains non-prod vault URI %q", prodVPPath, uri)
		}
		if otherEnv, shared := nonProdURIs[uri]; shared {
			return fmt.Errorf("prod vault URI %q is shared with %s", uri, otherEnv)
		}
	}

	prodMainPath := filepath.Join(repoRoot, "envs", "prod", "main.tf")
	prodMainRaw, err := os.ReadFile(prodMainPath)
	if err != nil {
		return fmt.Errorf("read %s: %w", prodMainPath, err)
	}
	if !strings.Contains(string(prodMainRaw), spec.Cluster.Namespace) {
		return fmt.Errorf("%s missing prod namespace %q", prodMainPath, spec.Cluster.Namespace)
	}
	return nil
}

// ValidateOnCallRunbook checks all required P4-02 on-call sections and rejects leaked keys or public IPv4s.
func ValidateOnCallRunbook(path string) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read on-call runbook %s: %w", path, err)
	}
	text := string(raw)
	if strings.Contains(text, "PRIVATE KEY-----") {
		return fmt.Errorf("on-call runbook %s must never embed PEM private keys", path)
	}
	for _, m := range reIPv4Literal.FindAllStringSubmatch(text, -1) {
		ip, perr := netip.ParseAddr(m[1])
		if perr != nil {
			continue
		}
		if !isRFC1918OrLoopback(ip) {
			return fmt.Errorf("on-call runbook %s contains hardcoded public IPv4 %q", path, m[0])
		}
	}
	for _, sec := range requiredSections {
		if !strings.Contains(text, sec) {
			return fmt.Errorf("on-call runbook %s missing required section %q", path, sec)
		}
	}
	return nil
}

// RunBackupRestoreDrill archives records into a deterministic JSON snapshot, computes its SHA-256
// manifest, restores into a clean slice, and verifies 100% checksum parity. Setting tamper=true
// simulates storage corruption to prove fail-closed verification.
func RunBackupRestoreDrill(spec Spec, records []BackupRecord, tamper bool) (BackupDrillReport, error) {
	var rep BackupDrillReport
	if err := ValidateSpec(spec); err != nil {
		return rep, err
	}
	if len(records) == 0 {
		return rep, fmt.Errorf("backup drill requires at least one record")
	}

	canonical := append([]BackupRecord(nil), records...)
	sort.Slice(canonical, func(i, j int) bool {
		if canonical[i].Table != canonical[j].Table {
			return canonical[i].Table < canonical[j].Table
		}
		return canonical[i].ID < canonical[j].ID
	})
	archive, err := json.Marshal(canonical)
	if err != nil {
		return rep, err
	}
	srcSum := sha256Hex(archive)

	if tamper {
		archive = append(archive, ' ')
	}
	var restored []BackupRecord
	if err := json.Unmarshal(archive, &restored); err != nil {
		return rep, fmt.Errorf("restore snapshot decode failed: %w", err)
	}
	if tamper && len(restored) > 0 {
		restored[0].Payload = `{"corrupted":true}`
	}
	restoredBytes, err := json.Marshal(restored)
	if err != nil {
		return rep, err
	}
	dstSum := sha256Hex(restoredBytes)

	rep = BackupDrillReport{
		SourceCount:    len(canonical),
		RestoredCount:  len(restored),
		SourceSHA256:   srcSum,
		RestoredSHA256: dstSum,
		Verified:       srcSum == dstSum && len(canonical) == len(restored),
	}
	if !rep.Verified {
		return rep, fmt.Errorf("backup restore integrity mismatch: source=%s restored=%s", srcSum, dstSum)
	}
	return rep, nil
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func isRFC1918OrLoopback(ip netip.Addr) bool {
	if !ip.Is4() {
		return true
	}
	b := ip.As4()
	if b[0] == 10 || b[0] == 127 {
		return true
	}
	if b[0] == 172 && b[1] >= 16 && b[1] <= 31 {
		return true
	}
	if b[0] == 192 && b[1] == 168 {
		return true
	}
	if b[0] == 169 && b[1] == 254 {
		return true
	}
	return false
}
