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

resource "datadack_launch_template" "web" {
  name         = "web"
  region       = "ap-south-3"
  machine_type = "dd.compute.8"
  image_id     = data.datadack_image.ubuntu.id
}

resource "datadack_autoscaling_group" "web" {
  name       = "web"
  min_size   = 2
  max_size   = 6
  subnet_ids = [datadack_subnet.app.id]

  # A change of the template replaces the VMs, a few at a time.
  launch_template_id      = datadack_launch_template.web.id
  launch_template_version = datadack_launch_template.web.version

  instance_refresh = {
    min_healthy_percent = 100
    max_healthy_percent = 150
  }
}
