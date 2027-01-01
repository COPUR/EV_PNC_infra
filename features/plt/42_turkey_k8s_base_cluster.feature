@PLT-33 @UC-PLT-34 @PLT-FS-06 @PLT-F42 @mvp-1
Feature: Turkey-region Kubernetes base cluster and Argo CD GitOps
  As the PLT DevOps platform agent
  I want Turkey-region Kubernetes cluster and network Terraform, a reusable Helm chart template,
  Argo CD app-of-apps manifests, and a one-command dev bootstrap in EV_PNC_infra
  So that the dev environment boots deterministically in Turkey while reusing modules from EV_PNC_infra-modules.

  Background:
    Given the private platform repository is "COPUR/EV_PNC_infra"
    And shared Terraform and Helm modules come from "COPUR/EV_PNC_infra-modules"
    And the workflow pattern is "/plt/turkey-k8s-base/evpnc-platform-infra/mvp-1/k8s-terraform-argocd/v01/provision"

  Scenario: Terraform provisions Turkey-region Kubernetes cluster and private network across all environments
    When the platform infrastructure check validates environments "dev", "test", "preprod", and "prod"
    Then each environment defines Terraform cluster and network configurations in "tr-istanbul-1" with warm standby "tr-ankara-1"
    And each environment uses private RFC1918 CIDRs with zero "0.0.0.0/0" wildcards
    And each environment sources shared infrastructure modules from "COPUR/EV_PNC_infra-modules"

  Scenario: Helm chart template and Argo CD app-of-apps wire dev GitOps from EV_PNC_infra
    When the platform infrastructure check validates the Helm chart template and Argo CD manifests
    Then "charts/ev-pnc-service-template/Chart.yaml" declares library dependency "ev-pnc-common" from "EV_PNC_infra-modules"
    And "argocd/app-of-apps.yaml" bootstraps child applications from "COPUR/EV_PNC_infra" with automated self-heal sync
    And "argocd/platform-applicationset.yaml" targets the Turkey-region platform environments

  Scenario: Dev environment boots from one command in dry-run verification mode
    When an operator runs the one-command dev bootstrap with "DEV_UP_DRY_RUN=1"
    Then the bootstrap validates Terraform cluster and network, Helm chart template, and Argo CD app-of-apps
    And exits successfully without requiring live cloud credentials

  Scenario: Infrastructure check fails closed when cluster, network, Helm, or Argo CD artifacts are missing
    Given a repository tree missing "cluster.tf", "argocd/app-of-apps.yaml", or containing "0.0.0.0/0"
    When the platform infrastructure check runs
    Then it fails closed with explicit validation errors
