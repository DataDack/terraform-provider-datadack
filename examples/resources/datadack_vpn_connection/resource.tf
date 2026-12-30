resource "datadack_vpc" "main" {
  name   = "shop"
  cidr   = "10.0.0.0/16"
  region = "ap-south-3"
}

resource "datadack_vpn_gateway" "office" {
  name   = "office"
  vpc_id = datadack_vpc.main.id
  type   = "site_to_site"
}

resource "datadack_customer_gateway" "office" {
  name      = "office"
  public_ip = "198.51.100.7"
}

resource "datadack_vpn_connection" "office" {
  name                = "office"
  vpn_gateway_id      = datadack_vpn_gateway.office.id
  customer_gateway_id = datadack_customer_gateway.office.id
  remote_cidrs        = ["192.168.0.0/24"]
}
