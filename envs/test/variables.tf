variable "primary_region" { default = "tr-istanbul-1" }
variable "standby_region" { default = "tr-ankara-1" }
variable "static_egress_ip_ref" { type = string }
variable "gateway_allowed_cidrs" { type = list(string) }
