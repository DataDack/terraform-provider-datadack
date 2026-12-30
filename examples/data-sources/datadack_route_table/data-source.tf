data "datadack_vpc" "main" {
  name = "shop"
}

# The VPC's main route table.
data "datadack_route_table" "main" {
  vpc_id = data.datadack_vpc.main.id
}
