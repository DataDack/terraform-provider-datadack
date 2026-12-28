data "datadack_vpc" "main" {
  name = "shop"
}

data "datadack_security_group" "web" {
  name   = "web"
  vpc_id = data.datadack_vpc.main.id
}
