resource "datadack_vpc" "main" {
  name   = "shop"
  cidr   = "10.0.0.0/16"
  region = "ap-south-3"
}

resource "datadack_target_group" "web" {
  name                          = "web"
  vpc_id                        = datadack_vpc.main.id
  port                          = 8080
  algorithm                     = "least_connections"
  health_check_path             = "/healthz"
  health_check_interval_seconds = 10
}
