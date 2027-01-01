package main

import (
	"bytes"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestPlatformInfraValid(t *testing.T) {
	root := filepath.Join("..", "..")
	if errs := validate(root); len(errs) != 0 {
		t.Fatalf("expected 0 validation errors, got: %v", errs)
	}
}

func TestGherkinSpecsDeclareTraceabilityAndWorkflowPattern(t *testing.T) {
	root := filepath.Join("..", "..")
	specs := []string{
		filepath.Join(root, "features", "plt", "42_turkey_k8s_base_cluster.feature"),
		filepath.Join(root, "features", "backlog", "plt_33.feature"),
	}
	for _, spec := range specs {
		data, err := os.ReadFile(spec)
		if err != nil {
			t.Fatalf("missing Gherkin spec %s: %v", spec, err)
		}
		text := string(data)
		for _, token := range []string{
			"@PLT-33",
			"@UC-PLT-34",
			"@PLT-FS-06",
			"@PLT-F42",
			"tr-istanbul-1",
			"tr-ankara-1",
			"EV_PNC_infra-modules",
			"/plt/turkey-k8s-base/evpnc-platform-infra/mvp-1/k8s-terraform-argocd/v01/provision",
		} {
			if !strings.Contains(text, token) {
				t.Fatalf("spec %s missing expected token %q", spec, token)
			}
		}
	}
}

func TestTurkeyK8sClusterNetworkHelmArgoAndDevUpValidation(t *testing.T) {
	root := filepath.Join("..", "..")

	if errs := validateTurkeyClusterAndNetwork(root); len(errs) != 0 {
		t.Fatalf("expected 0 Turkey cluster/network errors, got: %v", errs)
	}
	if errs := validateHelmTemplate(root); len(errs) != 0 {
		t.Fatalf("expected 0 Helm template errors, got: %v", errs)
	}
	if errs := validateArgoCDAppOfApps(root); len(errs) != 0 {
		t.Fatalf("expected 0 Argo CD app-of-apps errors, got: %v", errs)
	}
	if errs := validateOneCommandDevUp(root); len(errs) != 0 {
		t.Fatalf("expected 0 one-command dev-up errors, got: %v", errs)
	}
}

func TestOneCommandDevUpDryRunExecutesCleanly(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatalf("abs root: %v", err)
	}
	cmd := exec.Command("bash", filepath.Join("scripts", "dev-up.sh"))
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "DEV_UP_DRY_RUN=1", "EV_PNC_ENV=dev")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("expected dev-up.sh dry-run to succeed, err=%v, output:\n%s", err, string(out))
	}
	output := string(out)
	for _, want := range []string{
		"tr-istanbul-1",
		"tr-ankara-1",
		"ev-pnc-service-template",
		"app-of-apps.yaml",
		"DEV_UP_OK",
	} {
		if !strings.Contains(output, want) {
			t.Fatalf("dev-up.sh output missing %q:\n%s", want, output)
		}
	}
}

func TestRejectsWildcardPublicIPAndMissingPlatformArtifacts(t *testing.T) {
	tmp := t.TempDir()
	for _, env := range envs {
		dir := filepath.Join(tmp, "envs", env)
		_ = os.MkdirAll(dir, 0o755)
		for _, f := range reqEnvFiles {
			_ = os.WriteFile(filepath.Join(dir, f), []byte(`cidr = "10.0.1.0/24"`), 0o644)
		}
	}
	_ = os.WriteFile(filepath.Join(tmp, "envs", "prod", "egress-allowlist.tf"), []byte(`cidr = "0.0.0.0/0"`), 0o644)
	_ = os.WriteFile(filepath.Join(tmp, "envs", "dev", "network.tf"), []byte(`cidr = "8.8.8.8/32"`), 0o644)

	errs := validate(tmp)
	if len(errs) == 0 {
		t.Fatalf("expected validation errors for wildcard, public IP, and missing Helm/Argo/dev-up artifacts")
	}
	joined := strings.Join(errs, "\n")
	for _, want := range []string{
		"0.0.0.0/0",
		"non-RFC1918/loopback IPv4",
		"ev-pnc-service-template",
		"app-of-apps.yaml",
		"dev-up.sh",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("expected validation errors to mention %q, got:\n%s", want, joined)
		}
	}
}

func TestIsAllowedIPCoversPrivateAndPublicRanges(t *testing.T) {
	cases := []struct {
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
		{"172.32.0.1", false},
	}
	for _, tc := range cases {
		addr := netip.MustParseAddr(tc.ip)
		if got := isAllowedIP(addr); got != tc.allowed {
			t.Fatalf("isAllowedIP(%s) = %v, want %v", tc.ip, got, tc.allowed)
		}
	}
	if got := workflowIDPattern(); got != "/plt/turkey-k8s-base/evpnc-platform-infra/mvp-1/k8s-terraform-argocd/v01/provision" {
		t.Fatalf("unexpected workflow pattern: %s", got)
	}

	root := filepath.Join("..", "..")
	var outBuf, errBuf bytes.Buffer
	if code := run(root, &outBuf, &errBuf); code != 0 {
		t.Fatalf("expected run() exit 0, got %d, stderr=%s", code, errBuf.String())
	}
	if !strings.Contains(outBuf.String(), "infra-check: OK") {
		t.Fatalf("expected OK summary, got: %s", outBuf.String())
	}

	outBuf.Reset()
	errBuf.Reset()
	if code := run(t.TempDir(), &outBuf, &errBuf); code != 1 {
		t.Fatalf("expected run() exit 1 on empty dir, got %d", code)
	}
	if !strings.Contains(errBuf.String(), "ERROR:") {
		t.Fatalf("expected ERROR output on stderr, got: %s", errBuf.String())
	}
}
