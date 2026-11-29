terraform { required_version = ">= 1.6.0" }
locals { common_tags = { project = "ev-pnc", component = "platform-core", env = "preprod", owner = "platform-squad" } }
module "platform_namespace" { source = "git::https://github.com/COPUR/EV_PNC_infra-modules.git//terraform/modules/k8s-namespace?ref=main"
  namespace_name = "ev-pnc-preprod"
  tags = local.common_tags }
module "platform_postgres_ha" { source = "git::https://github.com/COPUR/EV_PNC_infra-modules.git//terraform/modules/postgres-ha?ref=main"
  instance_name = "ev-pnc-pg-preprod"
  standby_region = var.standby_region
  kms_key_ref = local.vault_partitions.oauth_oidc
  tags = merge(local.common_tags, { component = "platform-db" }) }
module "platform_cache" { source = "git::https://github.com/COPUR/EV_PNC_infra-modules.git//terraform/modules/redis-cache?ref=main"
  cluster_name = "ev-pnc-valkey-preprod"
  auth_secret_ref = "${local.vault_partitions.oauth_oidc}/valkey-auth"
  tags = merge(local.common_tags, { component = "platform-cache" }) }
module "platform_mtls_gateway" { source = "git::https://github.com/COPUR/EV_PNC_infra-modules.git//terraform/modules/mtls-gateway?ref=main"
  gateway_name = "ev-pnc-edge-gw-preprod"
  truststore_secret_ref = "${local.vault_partitions.hub_mtls}/partner-truststore"
  allowed_ingress_cidrs = var.gateway_allowed_cidrs
  tags = merge(local.common_tags, { component = "edge-gateway" }) }
