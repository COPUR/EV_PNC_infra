package main

import (
	"net/netip"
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

func TestIsAllowedIPAllBranches(t *testing.T) {
	cases := []struct {
		ip   string
		want bool
	}{
		{"10.0.0.1", true},
		{"127.0.0.1", true},
		{"172.16.0.1", true},
		{"192.168.1.1", true},
		{"169.254.1.1", true},
		{"8.8.8.8", false},
		{"::1", true},
	}
	for _, tc := range cases {
		addr := netip.MustParseAddr(tc.ip)
		if got := isAllowedIP(addr); got != tc.want {
			t.Fatalf("isAllowedIP(%s) = %v, want %v", tc.ip, got, tc.want)
		}
	}
}

func TestValidateMissingEnvDirAndMain(t *testing.T) {
	if errs := validate(t.TempDir()); len(errs) == 0 {
		t.Fatalf("expected errors for empty root")
	}
	orig, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	defer func() { _ = os.Chdir(orig) }()
	if err := os.Chdir(filepath.Join(orig, "..", "..")); err != nil {
		t.Fatalf("chdir: %v", err)
	}
	main()
}
