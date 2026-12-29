data "datadack_image" "ubuntu" {
  os      = "ubuntu"
  version = "24.04"
}

resource "datadack_launch_template" "web" {
  name               = "web"
  region             = "ap-south-3"
  machine_type       = "dd.compute.8"
  image_id           = data.datadack_image.ubuntu.id
  security_group_ids = [datadack_security_group.web.id]
  billing_cycle      = "hourly"

  user_data = <<-EOT
    #cloud-config
    packages: [nginx]
  EOT
}

resource "datadack_vpc" "main" {
  name   = "shop"
  cidr   = "10.0.0.0/16"
  region = "ap-south-3"
}

resource "datadack_security_group" "web" {
  name   = "web"
  vpc_id = datadack_vpc.main.id
}
