resource "datadack_vpc" "main" {
  name                = "shop"
  cidr                = "10.0.0.0/16"
  region              = "ap-south-3"
  enable_network_acls = true
}

resource "datadack_subnet" "app" {
  name              = "app-1"
  vpc_id            = datadack_vpc.main.id
  cidr              = "10.0.0.0/24"
  availability_zone = "ap-south-3a"
}

resource "datadack_network_acl" "app" {
  name   = "app"
  vpc_id = datadack_vpc.main.id
}

resource "datadack_network_acl_rule" "https" {
  network_acl_id = datadack_network_acl.app.id
  rule_number    = 100
  direction      = "inbound"
  action         = "allow"
  protocol       = "tcp"
  from_port      = 443
  to_port        = 443
  cidr           = "0.0.0.0/0"
}

resource "datadack_network_acl_rule" "out" {
  network_acl_id = datadack_network_acl.app.id
  rule_number    = 100
  direction      = "outbound"
  action         = "allow"
  cidr           = "0.0.0.0/0"
}

resource "datadack_network_acl_association" "app" {
  network_acl_id = datadack_network_acl.app.id
  subnet_id      = datadack_subnet.app.id

  # Without its rules the ACL would cut the subnet off.
  depends_on = [
    datadack_network_acl_rule.https,
    datadack_network_acl_rule.out,
  ]
}
