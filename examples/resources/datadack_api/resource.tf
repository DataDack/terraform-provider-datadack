resource "datadack_api" "shop" {
  name        = "shop"
  description = "What the shop's pages call"

  cors = {
    allow_origins = ["https://shop.example.com"]
    allow_methods = ["GET", "POST"]
    allow_headers = ["content-type", "authorization"]
  }
}

output "address" {
  value = datadack_api.shop.endpoint
}
