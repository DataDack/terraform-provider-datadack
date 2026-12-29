data "datadack_autoscaling_group" "web" {
  name = "web"
}

output "addresses" {
  value = data.datadack_autoscaling_group.web.vms[*].private_ip
}
