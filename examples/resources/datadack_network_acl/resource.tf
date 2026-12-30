resource "datadack_vpc" "main" {
  name   = "shop"
  cidr   = "10.0.0.0/16"
  region = "ap-south-3"
}

resource "datadack_network_acl" "app" {
  name   = "app"
  vpc_id = datadack_vpc.main.id
}
