locals {
  test_cluster = {
    cluster_name              = "ev-pnc-k8s-test"
    env                       = "test"
    primary_region            = var.primary_region
    standby_region            = var.standby_region
    kubernetes_version        = var.kubernetes_version
    private_endpoint_only     = true
    secrets_kms_partition_ref = local.vault_partitions.oauth_oidc
    vpc_cidr                  = local.test_network.vpc_cidr
    private_subnets           = local.test_network.private_subnets
    node_groups = {
      platform = {
        min_size     = 2
        desired_size = 3
        max_size     = 6
      }
    }
    gitops_bootstrap_repo = "https://github.com/COPUR/EV_PNC_infra.git"
    modules_repo          = "https://github.com/COPUR/EV_PNC_infra-modules.git"
  }
}

resource "terraform_data" "turkey_k8s_cluster" {
  input = local.test_cluster
  depends_on = [
    terraform_data.turkey_vpc_network
  ]
}
