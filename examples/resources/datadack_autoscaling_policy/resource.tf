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
  name               = "web"
  min_size           = 1
  max_size           = 6
  launch_template_id = datadack_launch_template.web.id
  subnet_ids         = [datadack_subnet.app.id]
}

# Adds VMs when they are busier than this on average, and removes them again.
resource "datadack_autoscaling_policy" "cpu" {
  name                 = "cpu"
  autoscaling_group_id = datadack_autoscaling_group.web.id
  metric               = "cpu_used_pct"
  target_value         = 60
}
