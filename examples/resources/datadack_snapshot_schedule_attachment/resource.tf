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
}

resource "datadack_snapshot_schedule" "nightly" {
  name        = "nightly"
  frequency   = "daily"
  time_of_day = "03:30"
  keep_count  = 7
}

resource "datadack_snapshot_schedule_attachment" "web" {
  snapshot_schedule_id = datadack_snapshot_schedule.nightly.id
  vm_id                = datadack_vm.web.id
}
