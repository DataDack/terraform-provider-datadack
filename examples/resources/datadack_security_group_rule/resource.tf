resource "datadack_vpc" "main" {
  name   = "shop"
  cidr   = "10.0.0.0/16"
  region = "ap-south-3"
}

resource "datadack_security_group" "web" {
  name   = "web"
  vpc_id = datadack_vpc.main.id
}

resource "datadack_security_group" "database" {
  name   = "database"
  vpc_id = datadack_vpc.main.id
}

# HTTPS from everywhere.
resource "datadack_security_group_rule" "https" {
  security_group_id = datadack_security_group.web.id
  description       = "HTTPS"
  direction         = "inbound"
  protocol          = "tcp"
  from_port         = 443
  to_port           = 443
  cidr              = "0.0.0.0/0"
}

# PostgreSQL, only from the web servers.
resource "datadack_security_group_rule" "postgres" {
  security_group_id            = datadack_security_group.database.id
  direction                    = "inbound"
  protocol                     = "tcp"
  from_port                    = 5432
  to_port                      = 5432
  referenced_security_group_id = datadack_security_group.web.id
}
