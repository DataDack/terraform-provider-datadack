data "datadack_availability_zones" "available" {
  region = "ap-south-3"
}

output "zones" {
  value = data.datadack_availability_zones.available.codes
}
