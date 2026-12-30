resource "datadack_api_key" "partner" {
  name = "partner"
}

output "key" {
  value     = datadack_api_key.partner.value
  sensitive = true
}
