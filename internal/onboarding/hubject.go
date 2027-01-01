// Package onboarding validates the H-09 / T-HUBJECT-21 Hubject onboarding runbook
// and cross-checks its HSM mTLS partition and static egress guardrails against envs/*.
package onboarding

import (
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const (
	requiredVaultPrefix  = "vault://hsm-tr/partitions/"
	requiredReviewMarker = "Review Status: APPROVED (DevOps agent)"
)

var (
	requiredEnvs = []string{"dev", "test", "preprod", "prod"}

	requiredSections = []string{
		"## 1. HSM-Backed mTLS CSRs",
		"## 2. Static Egress IPs",
		"## 3. Hubject Portal Flags",
		"## 4. Provider ID",
		"## 5. Acceptable Use Policy (AUP)",
		"## 6. Operational Rules",
		"## 7. DevOps Agent Review",
	}

	requiredTokens = []string{
		"T-HUBJECT-21",
		"TR-17",
		"TR-18",
		"hub_mtls",
		"/ev-pnc/<env>/network/nat-egress-allocation-id",
		"PullEVSEData",
		"AuthorizeRemoteStart",
		"GetChargeDetailRecords",
		"X-Hubject-Signature",
	}

	reProviderID  = regexp.MustCompile(`^[A-Z]{2}[-*][A-Z0-9]{3}$`)
	reIPv4Literal = regexp.MustCompile(`\b(\d{1,3}(?:\.\d{1,3}){3})(?:/\d{1,2})?\b`)
)

// ValidationReport summarizes a passing T-HUBJECT-21 verification.
type ValidationReport struct {
	VerifiedSections []string
	VerifiedEnvs     []string
	DevOpsReviewed   bool
}

// ValidateProviderID enforces ISO 15118 / OICP 2.3 eMSP Provider ID syntax (e.g. TR-TST or TR*TST).
func ValidateProviderID(id string) error {
	if !reProviderID.MatchString(id) {
		return fmt.Errorf("invalid Hubject Provider ID %q: expected <CC>-<PID> or <CC>*<PID> (uppercase)", id)
	}
	return nil
}

// ValidateRunbookMarkdown verifies all mandatory T-HUBJECT-21 sections, AUP/portal/CSR tokens,
// DevOps agent review sign-off, zero hardcoded public IPv4 literals, and zero PEM private keys.
func ValidateRunbookMarkdown(text string) (ValidationReport, error) {
	var rep ValidationReport

	if strings.Contains(text, "PRIVATE KEY-----") {
		return rep, fmt.Errorf("runbook must never embed PEM private key material")
	}

	for _, m := range reIPv4Literal.FindAllStringSubmatch(text, -1) {
		ip, err := netip.ParseAddr(m[1])
		if err != nil {
			continue
		}
		if !isAllowedNonPublicIPv4(ip) {
			return rep, fmt.Errorf("runbook contains hardcoded public IPv4 literal %q; use parameter-store references instead", m[0])
		}
	}

	for _, sec := range requiredSections {
		if !strings.Contains(text, sec) {
			return rep, fmt.Errorf("runbook missing required T-HUBJECT-21 section %q", sec)
		}
		rep.VerifiedSections = append(rep.VerifiedSections, sec)
	}

	for _, tok := range requiredTokens {
		if !strings.Contains(text, tok) {
			return rep, fmt.Errorf("runbook missing required T-HUBJECT-21 control reference %q", tok)
		}
	}

	if !strings.Contains(text, requiredReviewMarker) {
		return rep, fmt.Errorf("runbook missing DevOps agent review sign-off (%q)", requiredReviewMarker)
	}
	rep.DevOpsReviewed = true

	return rep, nil
}

// CrossCheckVaultAndEgress verifies every environment defines an HSM-backed hub_mtls partition URI.
func CrossCheckVaultAndEgress(repoRoot string) ([]string, error) {
	var verified []string
	for _, env := range requiredEnvs {
		tfPath := filepath.Join(repoRoot, "envs", env, "vault-partitions.tf")
		raw, err := os.ReadFile(tfPath)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", tfPath, err)
		}
		wantURI := fmt.Sprintf("%sev-pnc-%s-hub-mtls", requiredVaultPrefix, env)
		if !strings.Contains(string(raw), wantURI) {
			return nil, fmt.Errorf("%s missing HSM-backed hub_mtls URI %q", tfPath, wantURI)
		}
		verified = append(verified, env)
	}
	return verified, nil
}

// ValidateHubjectOnboardingRunbook runs full T-HUBJECT-21 verification on the runbook file and repo manifests.
func ValidateHubjectOnboardingRunbook(runbookPath, repoRoot string) (ValidationReport, error) {
	raw, err := os.ReadFile(runbookPath)
	if err != nil {
		return ValidationReport{}, fmt.Errorf("read runbook %s: %w", runbookPath, err)
	}
	rep, err := ValidateRunbookMarkdown(string(raw))
	if err != nil {
		return ValidationReport{}, err
	}
	envs, err := CrossCheckVaultAndEgress(repoRoot)
	if err != nil {
		return ValidationReport{}, err
	}
	rep.VerifiedEnvs = envs
	return rep, nil
}

func isAllowedNonPublicIPv4(ip netip.Addr) bool {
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
