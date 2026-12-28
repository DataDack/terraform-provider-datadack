data "datadack_vpc" "main" {
  name = "shop"
}

data "datadack_subnet" "app" {
  name   = "app-1"
  vpc_id = data.datadack_vpc.main.id
}
