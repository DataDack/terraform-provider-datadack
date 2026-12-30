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
  vpc_id      = datadack_vpc.main.id
  peer_vpc_id = datadack_vpc.tools.id
  auto_accept = true
}

# The table that every VPC comes with.
data "datadack_route_table" "main" {
  vpc_id = datadack_vpc.main.id
}

resource "datadack_route" "tools" {
  route_table_id   = data.datadack_route_table.main.id
  destination_cidr = datadack_vpc.tools.cidr
  vpc_peering_id   = datadack_vpc_peering.tools.id
}
