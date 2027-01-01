@PLT-33 @UC-PLT-BACKLOG @PLT-FS-BACKLOG @PLT-F-33 @UC-PLT-34 @PLT-FS-06 @PLT-F42
Feature: P1-02 Kubernetes base in a Turkey region (PLT-33 backlog traceability)
  As the PLT Platform squad
  I want P1-02 (PLT-33) tracked against UC-PLT-34, PLT-FS-06, and PLT-F42
  So that Terraform cluster and network, Helm chart template, Argo CD app-of-apps,
  and one-command dev bootstrap are verified on every pull request.

  Scenario: P1-02 acceptance criteria are enforced by infra-check and one-command dev-up
    Given private environments reside in "COPUR/EV_PNC_infra" and modules come from "COPUR/EV_PNC_infra-modules"
    And workflow pattern "/plt/turkey-k8s-base/evpnc-platform-infra/mvp-1/k8s-terraform-argocd/v01/provision" is registered
    When "go run ./cmd/infra-check" and "DEV_UP_DRY_RUN=1 ./scripts/dev-up.sh" are executed
    Then Terraform cluster and network for "tr-istanbul-1" and "tr-ankara-1" pass validation
    And Helm chart template "charts/ev-pnc-service-template" and Argo CD "argocd/app-of-apps.yaml" pass validation
    And dev environment bootstrap succeeds from one command
