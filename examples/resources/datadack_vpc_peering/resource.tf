resource "datadack_vpc" "main" {
  name   = "shop"
  cidr   = "10.0.0.0/16"
  region = "ap-south-3"
}

resource "datadack_vpc" "tools" {
  name   = "tools"
  cidr   = "10.1.0.0/16"
  region = "ap-south-3"
}

resource "datadack_vpc_peering" "tools" {
  name        = "shop-tools"
  vpc_id      = datadack_vpc.main.id
  peer_vpc_id = datadack_vpc.tools.id
  auto_accept = true
}
