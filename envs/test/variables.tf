variable "primary_region" { default = "tr-istanbul-1" }
variable "standby_region" { default = "tr-ankara-1" }
variable "vpc_cidr" { default = "10.51.0.0/16" }
variable "kubernetes_version" { default = "1.31" }
variable "static_egress_ip_ref" { type = string }
variable "gateway_allowed_cidrs" { type = list(string) }
