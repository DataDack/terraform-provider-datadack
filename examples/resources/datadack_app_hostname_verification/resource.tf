resource "datadack_app" "web" {
  repository = "shop-dev/web"
}

resource "datadack_app_hostname" "www" {
  app_id   = datadack_app.web.id
  hostname = "www.example.com"
}

# Create the DNS records here, with the provider of the domain's DNS, and name
# them in depends_on below.

resource "datadack_app_hostname_verification" "www" {
  hostname = datadack_app_hostname.www.hostname
}
