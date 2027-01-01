locals {
  dev_network = {
    env             = "dev"
    primary_region  = var.primary_region
    standby_region  = var.standby_region
    vpc_cidr        = var.vpc_cidr
    private_subnets = ["10.50.10.0/24", "10.50.11.0/24"]
    pod_cidr        = "10.50.64.0/18"
    service_cidr    = "10.50.128.0/20"
    nat_egress_ref  = var.static_egress_ip_ref
    module_source   = "git::https://github.com/COPUR/EV_PNC_infra-modules.git//terraform/modules/mtls-gateway?ref=main"
  }
}

resource "terraform_data" "turkey_vpc_network" {
  input = local.dev_network
}
