resource "datadack_domain" "main" {
  name = "example.com"
}

# Create the DNS record here, with the provider of the domain's DNS and the
# verification_record_ values of the domain.

resource "datadack_domain_verification" "main" {
  domain = datadack_domain.main.name

  timeouts = {
    create = "1h"
  }
}
