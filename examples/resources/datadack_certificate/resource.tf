variable "certificate" {
  type = string
}

variable "private_key" {
  type      = string
  sensitive = true
}

resource "datadack_app" "web" {
  repository = "shop-dev/web"
}

resource "datadack_app_hostname" "www" {
  app_id   = datadack_app.web.id
  hostname = "www.example.com"
}

resource "datadack_certificate" "www" {
  certificate = var.certificate
  private_key = var.private_key

  # The certificate must cover a hostname that the account has.
  depends_on = [datadack_app_hostname.www]

  lifecycle {
    create_before_destroy = true
  }
}
