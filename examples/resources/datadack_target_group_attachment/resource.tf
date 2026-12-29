data "datadack_image" "ubuntu" {
  os      = "ubuntu"
  version = "24.04"
}

resource "datadack_vpc" "main" {
  name   = "shop"
  cidr   = "10.0.0.0/16"
  region = "ap-south-3"
}

resource "datadack_subnet" "app" {
  name              = "app-1"
  vpc_id            = datadack_vpc.main.id
  cidr              = "10.0.0.0/24"
  availability_zone = "ap-south-3a"
}

resource "datadack_target_group" "web" {
  name   = "web"
  vpc_id = datadack_vpc.main.id
  port   = 8080
}

resource "datadack_vm" "web" {
  count        = 2
  name         = "web-${count.index + 1}"
  machine_type = "dd.compute.8"
  image_id     = data.datadack_image.ubuntu.id
  subnet_id    = datadack_subnet.app.id
}

resource "datadack_target_group_attachment" "web" {
  count           = 2
  target_group_id = datadack_target_group.web.id
  vm_id           = datadack_vm.web[count.index].id
}
