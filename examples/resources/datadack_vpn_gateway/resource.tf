resource "datadack_vpc" "main" {
  name   = "shop"
  cidr   = "10.0.0.0/16"
  region = "ap-south-3"
}

# For laptops and phones.
resource "datadack_vpn_gateway" "team" {
  name   = "team"
  vpc_id = datadack_vpc.main.id
  type   = "wireguard"
}

resource "datadack_vpn_user" "asha" {
  vpn_gateway_id = datadack_vpn_gateway.team.id
  name           = "asha-laptop"
}
