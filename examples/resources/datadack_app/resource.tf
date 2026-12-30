# The account is connected to the GitHub organisation shop-dev, in the console.
resource "datadack_app" "web" {
  repository = "shop-dev/web"
  framework  = "nextjs"
  subdomain  = "shop-web"

  environment = {
    API_URL = "https://api.example.com"
  }
}

output "merge_this" {
  value = datadack_app.web.setup_pull_request_url
}
