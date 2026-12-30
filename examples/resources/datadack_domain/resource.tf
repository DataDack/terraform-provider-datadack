resource "datadack_domain" "main" {
  name = "example.com"
}

# Create this record where the domain's DNS is.
output "record" {
  value = {
    type  = datadack_domain.main.verification_record_type
    name  = datadack_domain.main.verification_record_name
    value = datadack_domain.main.verification_record_value
  }
}
