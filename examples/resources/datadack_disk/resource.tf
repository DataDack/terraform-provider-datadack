resource "datadack_disk" "data" {
  name              = "data"
  size_gb           = 100
  availability_zone = "ap-south-3a"

  # Terraform refuses to destroy the disk while this is here.
  # lifecycle { prevent_destroy = true }
}
