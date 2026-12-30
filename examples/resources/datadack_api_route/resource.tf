resource "datadack_api" "shop" {
  name = "shop"
}

resource "datadack_api_integration" "web" {
  api_id = datadack_api.shop.id
  url    = "https://example.com"
}

resource "datadack_api_route" "order" {
  api_id         = datadack_api.shop.id
  route_key      = "GET /orders/{id}"
  integration_id = datadack_api_integration.web.id
  authorization  = "signed"
}

# All other requests.
resource "datadack_api_route" "rest" {
  api_id         = datadack_api.shop.id
  route_key      = "$default"
  integration_id = datadack_api_integration.web.id
}
