output "platform_namespace" { value = module.platform_namespace.namespace_name }
output "cluster_name" { value = local.preprod_cluster.cluster_name }
output "vpc_cidr" { value = local.preprod_network.vpc_cidr }
output "primary_region" { value = var.primary_region }
output "standby_region" { value = var.standby_region }
