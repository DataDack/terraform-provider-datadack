resource "datadack_vpc" "main" {
  name   = "shop"
  cidr   = "10.0.0.0/16"
  region = "ap-south-3"
}

resource "datadack_security_group" "web" {
  name        = "web"
  description = "Web servers"
  vpc_id      = datadack_vpc.main.id
}

# Lets the servers reach the internet. Without it they can answer, but not
# download updates, for example.
resource "datadack_security_group_rule" "out" {
  security_group_id = datadack_security_group.web.id
  direction         = "outbound"
  protocol          = "all"
  cidr              = "0.0.0.0/0"
}
