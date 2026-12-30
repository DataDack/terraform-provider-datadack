resource "datadack_api" "shop" {
  name = "shop"
}

resource "datadack_api_integration" "web" {
  api_id = datadack_api.shop.id
  url    = "https://example.com"
}

resource "datadack_api_authorizer" "login" {
  api_id = datadack_api.shop.id
  name   = "login"

  jwt = {
    issuer   = "https://login.example.com"
    audience = ["shop"]
  }
}

resource "datadack_api_route" "orders" {
  api_id         = datadack_api.shop.id
  route_key      = "GET /orders"
  integration_id = datadack_api_integration.web.id
  authorization  = "authorizer"
  authorizer_id  = datadack_api_authorizer.login.id
  scopes         = ["orders.read"]
}
