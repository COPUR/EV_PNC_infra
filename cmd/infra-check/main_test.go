package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPlatformInfraValid(t *testing.T) {
	root := filepath.Join("..", "..")
	if errs := validate(root); len(errs) != 0 {
		t.Fatalf("expected 0 validation errors, got: %v", errs)
	}
}

func TestRejectsWildcardAndPublicIP(t *testing.T) {
	tmp := t.TempDir()
	for _, env := range envs {
		dir := filepath.Join(tmp, "envs", env)
		_ = os.MkdirAll(dir, 0o755)
		for _, f := range reqEnvFiles {
			_ = os.WriteFile(filepath.Join(dir, f), []byte(`cidr = "10.0.1.0/24"`), 0o644)
		}
	}
	_ = os.WriteFile(filepath.Join(tmp, "envs", "prod", "egress-allowlist.tf"), []byte(`cidr = "0.0.0.0/0"`), 0o644)
	errs := validate(tmp)
	if len(errs) == 0 {
		t.Fatalf("expected error on 0.0.0.0/0")
	}
}
