data "datadack_image" "ubuntu" {
  os      = "ubuntu"
  version = "24.04"
}

resource "datadack_ssh_key" "laptop" {
  name       = "laptop"
  public_key = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIExampleExampleExampleExampleExampleExample me@laptop"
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

resource "datadack_security_group" "web" {
  name   = "web"
  vpc_id = datadack_vpc.main.id
}

resource "datadack_security_group_rule" "https" {
  security_group_id = datadack_security_group.web.id
  direction         = "inbound"
  protocol          = "tcp"
  from_port         = 443
  to_port           = 443
  cidr              = "0.0.0.0/0"
}

resource "datadack_security_group_rule" "out" {
  security_group_id = datadack_security_group.web.id
  direction         = "outbound"
  protocol          = "all"
  cidr              = "0.0.0.0/0"
}

resource "datadack_vm" "web" {
  name               = "web"
  machine_type       = "dd.compute.8"
  image_id           = data.datadack_image.ubuntu.id
  subnet_id          = datadack_subnet.app.id
  security_group_ids = [datadack_security_group.web.id]
  ssh_key_id         = datadack_ssh_key.laptop.id
  public_ip_type     = "static"

  user_data = <<-EOT
    #cloud-config
    packages: [nginx]
  EOT
}

output "address" {
  value = datadack_vm.web.public_ip
}
