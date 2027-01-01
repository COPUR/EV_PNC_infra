locals {
  test_network = {
    env             = "test"
    primary_region  = var.primary_region
    standby_region  = var.standby_region
    vpc_cidr        = var.vpc_cidr
    private_subnets = ["10.51.10.0/24", "10.51.11.0/24"]
    pod_cidr        = "10.51.64.0/18"
    service_cidr    = "10.51.128.0/20"
    nat_egress_ref  = var.static_egress_ip_ref
    module_source   = "git::https://github.com/COPUR/EV_PNC_infra-modules.git//terraform/modules/mtls-gateway?ref=main"
  }
}

resource "terraform_data" "turkey_vpc_network" {
  input = local.test_network
}
