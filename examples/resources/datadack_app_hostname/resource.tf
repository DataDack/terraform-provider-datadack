resource "datadack_app" "web" {
  repository = "shop-dev/web"
}

resource "datadack_app_hostname" "www" {
  app_id   = datadack_app.web.id
  hostname = "www.example.com"
}

# Create these where the DNS of example.com is.
output "dns_records" {
  value = {
    "www.example.com"                                    = "CNAME ${datadack_app_hostname.www.cname_target}"
    (datadack_app_hostname.www.verification_record_name) = "TXT ${datadack_app_hostname.www.verification_record_value}"
  }
}
