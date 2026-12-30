resource "datadack_vpc" "main" {
  name   = "shop"
  cidr   = "10.0.0.0/16"
  region = "ap-south-3"
}

resource "datadack_subnet" "public" {
  name              = "public"
  vpc_id            = datadack_vpc.main.id
  cidr              = "10.0.0.0/24"
  availability_zone = "ap-south-3a"
}

resource "datadack_subnet" "app" {
  name              = "app"
  vpc_id            = datadack_vpc.main.id
  cidr              = "10.0.1.0/24"
  availability_zone = "ap-south-3a"
}

# An address that stays the same when the gateway is replaced. Leave it out to
# let DataDack pick one.
resource "datadack_static_ip" "out" {
  name   = "out"
  region = "ap-south-3"
}

resource "datadack_nat_gateway" "out" {
  name         = "out"
  subnet_id    = datadack_subnet.public.id
  static_ip_id = datadack_static_ip.out.id
}

# The app subnet reaches the internet through it.
resource "datadack_route_table" "private" {
  name       = "private"
  vpc_id     = datadack_vpc.main.id
  subnet_ids = [datadack_subnet.app.id]
}

resource "datadack_route" "internet" {
  route_table_id   = datadack_route_table.private.id
  destination_cidr = "0.0.0.0/0"
  nat_gateway_id   = datadack_nat_gateway.out.id
}
