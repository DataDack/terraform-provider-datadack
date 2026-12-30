resource "datadack_ip_set" "offices" {
  name       = "offices"
  ip_version = "ipv4"
  entries = [
    { cidr = "192.0.2.0/24", comment = "Pune" },
    { cidr = "198.51.100.7/32", comment = "Delhi" },
  ]
}

resource "datadack_security_group" "admin" {
  name = "admin"
}

resource "datadack_security_group_rule" "ssh" {
  security_group_id = datadack_security_group.admin.id
  direction         = "inbound"
  protocol          = "tcp"
  from_port         = 22
  to_port           = 22
  ip_set_id         = datadack_ip_set.offices.id
}
