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

resource "datadack_vm" "web" {
  name         = "web"
  machine_type = "dd.compute.8"
  image_id     = data.datadack_image.ubuntu.id
  subnet_id    = datadack_subnet.app.id

  # When the VM is replaced, the disk moves to the new one first.
  lifecycle {
    create_before_destroy = true
  }
}

resource "datadack_disk" "data" {
  name              = "data"
  size_gb           = 100
  availability_zone = datadack_subnet.app.availability_zone
}

resource "datadack_disk_attachment" "data" {
  disk_id = datadack_disk.data.id
  vm_id   = datadack_vm.web.id
}
