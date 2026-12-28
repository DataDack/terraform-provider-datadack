data "datadack_availability_zones" "available" {
  region = "ap-south-3"
}

resource "datadack_vpc" "main" {
  name   = "shop"
  cidr   = "10.0.0.0/16"
  region = "ap-south-3"
}

# One subnet in each zone: 10.0.0.0/24, 10.0.1.0/24 and so on.
resource "datadack_subnet" "app" {
  count = length(data.datadack_availability_zones.available.codes)

  name              = "app-${count.index + 1}"
  vpc_id            = datadack_vpc.main.id
  cidr              = cidrsubnet(datadack_vpc.main.cidr, 8, count.index)
  availability_zone = data.datadack_availability_zones.available.codes[count.index]
}
