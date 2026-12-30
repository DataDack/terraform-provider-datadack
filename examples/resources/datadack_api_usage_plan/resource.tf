resource "datadack_api" "shop" {
  name = "shop"
}

resource "datadack_api_integration" "web" {
  api_id = datadack_api.shop.id
  url    = "https://example.com"
}

resource "datadack_api_route" "orders" {
  api_id           = datadack_api.shop.id
  route_key        = "GET /orders"
  integration_id   = datadack_api_integration.web.id
  api_key_required = true
}

resource "datadack_api_key" "partner" {
  name = "partner"
}

resource "datadack_api_usage_plan" "partners" {
  name        = "partners"
  api_key_ids = [datadack_api_key.partner.id]

  stages = [{
    api_id = datadack_api.shop.id
    stage  = "$default"
  }]

  throttle = {
    rate  = 10
    burst = 20
  }

  quota = {
    limit  = 100000
    period = "MONTH"
  }
}
