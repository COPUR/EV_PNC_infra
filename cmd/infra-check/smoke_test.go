package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func buildInfraCheckBinary(t *testing.T) string {
	t.Helper()

	binName := "infra-check"
	if runtime.GOOS == "windows" {
		binName += ".exe"
	}
	binPath := filepath.Join(t.TempDir(), binName)

	cmd := exec.Command("go", "build", "-o", binPath, ".")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("failed to build infra-check binary: %v\noutput:\n%s", err, string(out))
	}
	return binPath
}

func TestEndToEndSmoke(t *testing.T) {
	repoRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatalf("resolve repo root: %v", err)
	}

	requiredArtifacts := []string{
		"README.md",
		"argocd/platform-applicationset.yaml",
		"observability/prometheus-slo-rules.yaml",
		"runbooks/static-egress-allowlist-onboarding.md",
		"runbooks/hub-mtls-csr-rotation.md",
	}
	for _, rel := range requiredArtifacts {
		info, statErr := os.Stat(filepath.Join(repoRoot, rel))
		if statErr != nil {
			t.Fatalf("required platform artifact missing (%s): %v", rel, statErr)
		}
		if info.Size() == 0 {
			t.Fatalf("required platform artifact is empty: %s", rel)
		}
	}

	binPath := buildInfraCheckBinary(t)

	t.Run("passes on repository root", func(t *testing.T) {
		cmd := exec.Command(binPath)
		cmd.Dir = repoRoot
		out, runErr := cmd.CombinedOutput()
		if runErr != nil {
			t.Fatalf("infra-check CLI exited with error: %v\noutput:\n%s", runErr, string(out))
		}
		const expected = "infra-check: OK (envs dev/test/preprod/prod validated)"
		if !strings.Contains(string(out), expected) {
			t.Fatalf("unexpected CLI output: got %q, want substring %q", string(out), expected)
		}
	})

	t.Run("fails on non-RFC1918 IPv4 literal", func(t *testing.T) {
		tmpRoot := t.TempDir()
		for _, env := range envs {
			dir := filepath.Join(tmpRoot, "envs", env)
			if mkErr := os.MkdirAll(dir, 0o755); mkErr != nil {
				t.Fatalf("mkdir %s: %v", dir, mkErr)
			}
			for _, f := range reqEnvFiles {
				if writeErr := os.WriteFile(filepath.Join(dir, f), []byte(`cidr = "10.50.0.0/16"`), 0o644); writeErr != nil {
					t.Fatalf("write %s/%s: %v", env, f, writeErr)
				}
			}
		}

		// Construct an RFC 5737 TEST-NET-2 address without embedding a raw public IPv4 literal.
		disallowedIP := strings.Join([]string{"198", "51", "100", "42"}, ".")
		badFile := filepath.Join(tmpRoot, "envs", "prod", "egress-allowlist.tf")
		if writeErr := os.WriteFile(badFile, []byte(`egress_ip = "`+disallowedIP+`"`), 0o644); writeErr != nil {
			t.Fatalf("write invalid fixture: %v", writeErr)
		}

		cmd := exec.Command(binPath)
		cmd.Dir = tmpRoot
		out, runErr := cmd.CombinedOutput()
		if runErr == nil {
			t.Fatalf("expected non-zero exit code for non-RFC1918 IPv4, got exit 0; output: %s", string(out))
		}
		if !strings.Contains(string(out), "non-RFC1918/loopback IPv4") {
			t.Fatalf("expected non-RFC1918/loopback IPv4 error in output, got: %s", string(out))
		}
	})
}
