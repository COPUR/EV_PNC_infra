// Package vaultredaction enforces TR-18 Key Vault / HSM secret partitioning,
// Consent partition isolation, and T-GIREVE-12 CI log redaction.
package vaultredaction

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

const (
	// RequiredVaultURIPrefix is the sole permitted HSM/Vault URI scheme for TR-18 secrets.
	RequiredVaultURIPrefix = "vault://hsm-tr/partitions/"

	// RedactedMarker replaces every sensitive credential, token, signature, or private key block.
	RedactedMarker = "[REDACTED]"
)

var (
	requiredEnvironments = []string{"dev", "test", "preprod", "prod"}
	requiredPartitions   = []string{"pncp_iop", "hub_mtls", "opcp_oauth", "psp_secret", "consent"}
	requiredCategories   = []string{
		"pncp_client_secret",
		"roaming_tokens",
		"mtls_private_key",
		"opcp_oauth",
		"consent_signing",
	}
	consentOnlyWorkloads = []string{"consent-decision", "consent-registry"}
)

// SecretBinding maps a secret category to its dedicated HSM/Vault partition.
type SecretBinding struct {
	Name             string `json:"name"`
	Category         string `json:"category"`
	Partition        string `json:"partition"`
	HSMBacked        bool   `json:"hsm_backed"`
	HSMNonExportable bool   `json:"hsm_non_exportable"`
	RotationMode     string `json:"rotation_mode"`
}

// PartitionConfig defines a single environment Vault/HSM partition and its workload ACL.
type PartitionConfig struct {
	VaultURI         string   `json:"vault_uri"`
	HSMBacked        bool     `json:"hsm_backed"`
	IsolatedDomain   string   `json:"isolated_domain,omitempty"`
	AllowedWorkloads []string `json:"allowed_workloads"`
}

// EnvironmentConfig holds the partition table for an environment.
type EnvironmentConfig struct {
	Partitions map[string]PartitionConfig `json:"partitions"`
}

// Policy represents the declarative TR-18 Vault/HSM and T-GIREVE-12 security policy.
type Policy struct {
	SchemaVersion    string                       `json:"schema_version"`
	ControlID        string                       `json:"control_id"`
	CardID           string                       `json:"card_id"`
	UseCaseID        string                       `json:"use_case_id"`
	FeatureSetID     string                       `json:"feature_set_id"`
	FeatureID        string                       `json:"feature_id"`
	CIRedactionSuite string                       `json:"ci_redaction_suite"`
	WorkflowID       string                       `json:"workflow_id"`
	VaultURIPrefix   string                       `json:"vault_uri_prefix"`
	SecretBindings   []SecretBinding              `json:"secret_bindings"`
	Environments     map[string]EnvironmentConfig `json:"environments"`
}

// Clone returns a deep copy of Policy for safe mutation testing.
func (p Policy) Clone() Policy {
	cp := p
	cp.SecretBindings = slices.Clone(p.SecretBindings)
	cp.Environments = make(map[string]EnvironmentConfig, len(p.Environments))
	for env, cfg := range p.Environments {
		parts := make(map[string]PartitionConfig, len(cfg.Partitions))
		for k, v := range cfg.Partitions {
			vCopy := v
			vCopy.AllowedWorkloads = slices.Clone(v.AllowedWorkloads)
			parts[k] = vCopy
		}
		cp.Environments[env] = EnvironmentConfig{Partitions: parts}
	}
	return cp
}

// LoadPolicy reads and unmarshals the TR-18 JSON policy from disk.
func LoadPolicy(path string) (Policy, error) {
	var p Policy
	raw, err := os.ReadFile(path)
	if err != nil {
		return p, fmt.Errorf("read TR-18 policy %s: %w", path, err)
	}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&p); err != nil {
		return p, fmt.Errorf("decode TR-18 policy %s: %w", path, err)
	}
	return p, nil
}

// ValidatePolicy verifies TR-18 Vault/HSM confinement and Consent partition isolation.
func ValidatePolicy(p Policy) error {
	if p.ControlID != "TR-18" || p.CIRedactionSuite != "T-GIREVE-12" {
		return fmt.Errorf("unexpected TR-18 control metadata: control=%q suite=%q", p.ControlID, p.CIRedactionSuite)
	}
	if p.VaultURIPrefix != RequiredVaultURIPrefix {
		return fmt.Errorf("vault_uri_prefix %q must equal %q", p.VaultURIPrefix, RequiredVaultURIPrefix)
	}

	seenCategories := make(map[string]SecretBinding, len(p.SecretBindings))
	for _, b := range p.SecretBindings {
		if b.Name == "" || b.Category == "" || b.Partition == "" {
			return errors.New("secret binding contains empty name, category, or partition")
		}
		if !b.HSMBacked {
			return fmt.Errorf("secret binding %q must be HSM-backed", b.Name)
		}
		if b.Category == "mtls_private_key" && (!b.HSMNonExportable || b.Partition != "hub_mtls") {
			return fmt.Errorf("mTLS binding %q must reside in hub_mtls and be HSM non-exportable", b.Name)
		}
		if b.Category == "consent_signing" && b.Partition != "consent" {
			return fmt.Errorf("consent binding %q must reside exclusively in consent partition", b.Name)
		}
		if b.Category != "consent_signing" && b.Partition == "consent" {
			return fmt.Errorf("non-consent category %q must not use consent partition", b.Category)
		}
		seenCategories[b.Category] = b
	}
	for _, reqCat := range requiredCategories {
		if _, ok := seenCategories[reqCat]; !ok {
			return fmt.Errorf("missing required TR-18 secret binding category %q", reqCat)
		}
	}

	for _, env := range requiredEnvironments {
		envCfg, ok := p.Environments[env]
		if !ok {
			return fmt.Errorf("missing environment %q in TR-18 policy", env)
		}
		seenURIs := make(map[string]string, len(envCfg.Partitions))
		for _, partName := range requiredPartitions {
			part, exists := envCfg.Partitions[partName]
			if !exists {
				return fmt.Errorf("env %s: missing required partition %q", env, partName)
			}
			if !strings.HasPrefix(part.VaultURI, RequiredVaultURIPrefix) {
				return fmt.Errorf("env %s partition %s: URI %q must start with %q", env, partName, part.VaultURI, RequiredVaultURIPrefix)
			}
			expectedEnvSegment := "ev-pnc-" + env + "-"
			if !strings.Contains(part.VaultURI, expectedEnvSegment) {
				return fmt.Errorf("env %s partition %s: URI %q missing environment scope %q", env, partName, part.VaultURI, expectedEnvSegment)
			}
			if !part.HSMBacked {
				return fmt.Errorf("env %s partition %s: must be hsm_backed", env, partName)
			}
			if len(part.AllowedWorkloads) == 0 {
				return fmt.Errorf("env %s partition %s: allowed_workloads must not be empty", env, partName)
			}
			if prevPart, dup := seenURIs[part.VaultURI]; dup {
				return fmt.Errorf("env %s: partition %q shares Vault URI %q with %q", env, partName, part.VaultURI, prevPart)
			}
			seenURIs[part.VaultURI] = partName

			if partName == "consent" {
				if part.IsolatedDomain != "consent" || !strings.HasSuffix(part.VaultURI, "-consent") {
					return fmt.Errorf("env %s: consent partition must declare isolated_domain=consent and dedicated *-consent URI", env)
				}
				for _, wl := range part.AllowedWorkloads {
					if !slices.Contains(consentOnlyWorkloads, wl) {
						return fmt.Errorf("env %s: non-consent workload %q is forbidden on consent partition", env, wl)
					}
				}
			} else {
				for _, wl := range part.AllowedWorkloads {
					if slices.Contains(consentOnlyWorkloads, wl) {
						return fmt.Errorf("env %s: consent workload %q must not access non-consent partition %s", env, wl, partName)
					}
				}
			}
		}
	}
	return nil
}

var reQuotedString = regexp.MustCompile(`"([^"]+)"`)

// ValidateRepoEnvManifests ensures every envs/<env>/vault-partitions.tf references only
// HSM-backed vault://hsm-tr/partitions/ URIs matching the TR-18 policy with zero plaintext values.
func ValidateRepoEnvManifests(repoRoot string, p Policy) error {
	for _, env := range requiredEnvironments {
		tfPath := filepath.Join(repoRoot, "envs", env, "vault-partitions.tf")
		data, err := os.ReadFile(tfPath)
		if err != nil {
			return fmt.Errorf("read %s: %w", tfPath, err)
		}
		content := string(data)
		matches := reQuotedString.FindAllStringSubmatch(content, -1)
		if len(matches) == 0 {
			return fmt.Errorf("%s: expected vault URI literals", tfPath)
		}
		envCfg := p.Environments[env]
		for _, m := range matches {
			uri := m[1]
			if !strings.HasPrefix(uri, RequiredVaultURIPrefix) {
				return fmt.Errorf("%s: non-vault secret value %q violates TR-18", tfPath, uri)
			}
		}
		for _, tfKey := range []struct {
			tfURI      string
			policyPart string
		}{
			{envCfg.Partitions["hub_mtls"].VaultURI, "hub_mtls"},
			{envCfg.Partitions["opcp_oauth"].VaultURI, "opcp_oauth"},
			{envCfg.Partitions["psp_secret"].VaultURI, "psp_secret"},
		} {
			if !strings.Contains(content, tfKey.tfURI) {
				return fmt.Errorf("%s: missing expected %s URI %q", tfPath, tfKey.policyPart, tfKey.tfURI)
			}
		}
	}
	return nil
}

// CheckAccess evaluates whether workload is permitted to access partition in env.
func CheckAccess(p Policy, env, workload, partition string) error {
	envCfg, ok := p.Environments[env]
	if !ok {
		return fmt.Errorf("unknown environment %q", env)
	}
	part, ok := envCfg.Partitions[partition]
	if !ok {
		return fmt.Errorf("env %s: unknown partition %q", env, partition)
	}
	if !slices.Contains(part.AllowedWorkloads, workload) {
		return fmt.Errorf("env %s: workload %q denied access to partition %q", env, workload, partition)
	}
	return nil
}

type redactionRule struct {
	pattern     *regexp.Regexp
	replacement string
}

var redactionRules = []redactionRule{
	// PEM private key blocks (EC, RSA, PKCS#8, encrypted).
	{
		pattern:     regexp.MustCompile(`(?s)-----BEGIN [A-Z0-9 ]*PRIVATE KEY-----.*?-----END [A-Z0-9 ]*PRIVATE KEY-----`),
		replacement: RedactedMarker,
	},
	// JSON fields for PNCP client_secret, OAuth tokens, and roaming signatures.
	{
		pattern:     regexp.MustCompile(`(?i)("(?:client_secret|access_token|refresh_token|id_token|ocpi_token|payload-signature|x-hubject-signature)"\s*:\s*)"([^"]*)"`),
		replacement: `${1}"` + RedactedMarker + `"`,
	},
	// URL query / form-urlencoded / key=value fields.
	{
		pattern:     regexp.MustCompile(`(?i)\b(client_secret|access_token|refresh_token|id_token|ocpi_token|payload-signature|x-hubject-signature)=([^\s&"']+)`),
		replacement: `${1}=` + RedactedMarker,
	},
	// HTTP Authorization: Bearer <token> or Authorization: Token <token>.
	{
		pattern:     regexp.MustCompile(`(?i)\b(Authorization\s*:\s*(?:Bearer|Token)\s+)([^\s"']+)`),
		replacement: `${1}` + RedactedMarker,
	},
	// Unquoted HTTP header lines for GIREVE / Hubject signatures.
	{
		pattern:     regexp.MustCompile(`(?i)\b((?:payload-signature|x-hubject-signature)\s*:\s*)([^\s"',}]+)`),
		replacement: `${1}` + RedactedMarker,
	},
}

// RedactLog scrubs PNCP client_secret, OCPI Token, OPCP OAuth Bearer/access/refresh tokens,
// GIREVE/Hubject signatures, and PEM private keys while preserving correlation metadata.
func RedactLog(raw string) string {
	out := raw
	for _, r := range redactionRules {
		out = r.pattern.ReplaceAllString(out, r.replacement)
	}
	// Collapse accidental double markers if a rule runs on already-redacted input.
	out = strings.ReplaceAll(out, "[REDACTED][REDACTED]", RedactedMarker)
	return out
}

// VerifyRedactedLogStream enforces CI gate T-GIREVE-12: if any line still changes under
// RedactLog or contains a PEM private key header, verification fails closed.
func VerifyRedactedLogStream(lines []string) error {
	for idx, line := range lines {
		if strings.Contains(line, "PRIVATE KEY-----") {
			return fmt.Errorf("T-GIREVE-12 leak on line %d: unredacted PEM private key marker", idx)
		}
		if RedactLog(line) != line {
			return fmt.Errorf("T-GIREVE-12 leak on line %d: unredacted credential, token, or signature detected", idx)
		}
	}
	return nil
}
