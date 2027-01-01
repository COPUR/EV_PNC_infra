// Command infra-check validates platform Terraform environment structure and IP/CIDR guardrails.
package main

import (
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var (
	envs         = []string{"dev", "test", "preprod", "prod"}
	reqEnvFiles  = []string{"main.tf", "vault-partitions.tf", "egress-allowlist.tf", "terraform.tfvars.example"}
	reIPv4Literal = regexp.MustCompile(`\b(\d{1,3}(?:\.\d{1,3}){3})(?:/\d{1,2})?\b`)
)

func isAllowedIP(ip netip.Addr) bool {
	if !ip.Is4() {
		return true
	}
	b := ip.As4()
	// 10.0.0.0/8, 172.16.0.0/12, 192.168.0.0/16, 127.0.0.0/8, 169.254.0.0/16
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

func validate(root string) []string {
	var errs []string
	for _, env := range envs {
		for _, fname := range reqEnvFiles {
			p := filepath.Join(root, "envs", env, fname)
			data, err := os.ReadFile(p)
			if err != nil {
				errs = append(errs, fmt.Sprintf("missing or unreadable %s: %v", p, err))
				continue
			}
			text := string(data)
			if strings.Contains(text, "0.0.0.0/0") {
				errs = append(errs, fmt.Sprintf("envs/%s/%s: contains forbidden wildcard 0.0.0.0/0", env, fname))
			}
			for _, m := range reIPv4Literal.FindAllStringSubmatch(text, -1) {
				ip, perr := netip.ParseAddr(m[1])
				if perr != nil {
					continue
				}
				if !isAllowedIP(ip) {
					errs = append(errs, fmt.Sprintf("envs/%s/%s: non-RFC1918/loopback IPv4 %q", env, fname, m[0]))
				}
			}
		}
	}
	errs = append(errs, validateObservabilityBaseline(root)...)
	return errs
}

func main() {
	root, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "getwd: %v\n", err)
		os.Exit(1)
	}
	errs := validate(root)
	if len(errs) > 0 {
		for _, e := range errs {
			fmt.Fprintf(os.Stderr, "ERROR: %s\n", e)
		}
		os.Exit(1)
	}
	fmt.Println("infra-check: OK (envs dev/test/preprod/prod validated)")
}
