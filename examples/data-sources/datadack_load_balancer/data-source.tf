data "datadack_load_balancer" "web" {
  name = "web"
}

output "address" {
  value = data.datadack_load_balancer.web.dns_name
}
