// Command infra-check validates platform Terraform environment structure, Turkey-region
// Kubernetes cluster and network definitions, Helm chart template, Argo CD app-of-apps,
// one-command dev bootstrap, and IP/CIDR guardrails (P1-02 / PLT-33 / UC-PLT-34).
package main

import (
	"fmt"
	"io"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const turkeyK8sWorkflowPattern = "/plt/turkey-k8s-base/evpnc-platform-infra/mvp-1/k8s-terraform-argocd/v01/provision"

var (
	envs = []string{"dev", "test", "preprod", "prod"}
	reqEnvFiles = []string{
		"main.tf",
		"cluster.tf",
		"network.tf",
		"vault-partitions.tf",
		"egress-allowlist.tf",
		"variables.tf",
		"outputs.tf",
		"terraform.tfvars.example",
	}
	reIPv4Literal = regexp.MustCompile(`\b(\d{1,3}(?:\.\d{1,3}){3})(?:/\d{1,2})?\b`)
)

func workflowIDPattern() string {
	return turkeyK8sWorkflowPattern
}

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

func checkFileContains(root, rel string, requiredTokens []string) []string {
	full := filepath.Join(root, rel)
	data, err := os.ReadFile(full)
	if err != nil {
		return []string{fmt.Sprintf("missing or unreadable %s: %v", rel, err)}
	}
	text := string(data)
	var errs []string
	for _, token := range requiredTokens {
		if !strings.Contains(text, token) {
			errs = append(errs, fmt.Sprintf("%s: missing required token %q", rel, token))
		}
	}
	return errs
}

func validateTurkeyClusterAndNetwork(root string) []string {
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
		errs = append(errs, checkFileContains(root, filepath.Join("envs", env, "main.tf"), []string{
			"COPUR/EV_PNC_infra-modules",
		})...)
		errs = append(errs, checkFileContains(root, filepath.Join("envs", env, "cluster.tf"), []string{
			"turkey_k8s_cluster",
			"private_endpoint_only",
			"COPUR/EV_PNC_infra-modules",
		})...)
		errs = append(errs, checkFileContains(root, filepath.Join("envs", env, "network.tf"), []string{
			"turkey_vpc_network",
			"private_subnets",
			"pod_cidr",
			"service_cidr",
		})...)
		errs = append(errs, checkFileContains(root, filepath.Join("envs", env, "terraform.tfvars.example"), []string{
			"tr-istanbul-1",
			"tr-ankara-1",
			"vpc_cidr",
		})...)
	}
	return errs
}

func validateHelmTemplate(root string) []string {
	var errs []string
	errs = append(errs, checkFileContains(root, filepath.Join("charts", "ev-pnc-service-template", "Chart.yaml"), []string{
		"name: ev-pnc-service-template",
		"ev-pnc-common",
		"EV_PNC_infra-modules",
	})...)
	errs = append(errs, checkFileContains(root, filepath.Join("charts", "ev-pnc-service-template", "values.yaml"), []string{
		"tr-istanbul-1",
		"runAsNonRoot: true",
		"readOnlyRootFilesystem: true",
	})...)
	errs = append(errs, checkFileContains(root, filepath.Join("charts", "ev-pnc-service-template", "values-dev.yaml"), []string{
		"env: dev",
		"tr-istanbul-1",
	})...)
	for _, tpl := range []string{"deployment.yaml", "service.yaml", "networkpolicy.yaml", "pdb.yaml", "hpa.yaml"} {
		errs = append(errs, checkFileContains(root, filepath.Join("charts", "ev-pnc-service-template", "templates", tpl), []string{
			"ev-pnc-common.",
		})...)
	}
	return errs
}

func validateArgoCDAppOfApps(root string) []string {
	var errs []string
	errs = append(errs, checkFileContains(root, filepath.Join("argocd", "app-of-apps.yaml"), []string{
		"argoproj.io/v1alpha1",
		"kind: Application",
		"COPUR/EV_PNC_infra.git",
		"argocd/apps/dev",
		"selfHeal: true",
		"prune: true",
		turkeyK8sWorkflowPattern,
	})...)
	errs = append(errs, checkFileContains(root, filepath.Join("argocd", "platform-applicationset.yaml"), []string{
		"argoproj.io/v1alpha1",
		"kind: ApplicationSet",
		"COPUR/EV_PNC_infra.git",
		"charts/ev-pnc-service-template",
		"tr-istanbul-1",
		"tr-ankara-1",
	})...)
	errs = append(errs, checkFileContains(root, filepath.Join("argocd", "apps", "dev", "ev-pnc-platform-dev.yaml"), []string{
		"argoproj.io/v1alpha1",
		"kind: Application",
		"ev-pnc-dev",
		"charts/ev-pnc-service-template",
		"values-dev.yaml",
	})...)
	return errs
}

func validateOneCommandDevUp(root string) []string {
	var errs []string
	errs = append(errs, checkFileContains(root, filepath.Join("scripts", "dev-up.sh"), []string{
		"tr-istanbul-1",
		"tr-ankara-1",
		"ev-pnc-service-template",
		"app-of-apps.yaml",
		"DEV_UP_OK",
	})...)
	errs = append(errs, checkFileContains(root, "Makefile", []string{
		"dev-up:",
		"scripts/dev-up.sh",
	})...)
	return errs
}

func validate(root string) []string {
	var errs []string
	errs = append(errs, validateTurkeyClusterAndNetwork(root)...)
	errs = append(errs, validateHelmTemplate(root)...)
	errs = append(errs, validateArgoCDAppOfApps(root)...)
	errs = append(errs, validateOneCommandDevUp(root)...)
	return errs
}

func run(root string, stdout, stderr io.Writer) int {
	errs := validate(root)
	if len(errs) > 0 {
		for _, e := range errs {
			fmt.Fprintf(stderr, "ERROR: %s\n", e)
		}
		return 1
	}
	fmt.Fprintln(stdout, "infra-check: OK (envs dev/test/preprod/prod, Turkey K8s cluster/network, Helm template, Argo CD app-of-apps, and dev-up validated)")
	return 0
}

func main() {
	root, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "getwd: %v\n", err)
		os.Exit(1)
	}
	os.Exit(run(root, os.Stdout, os.Stderr))
}
