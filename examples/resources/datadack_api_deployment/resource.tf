resource "datadack_api" "shop" {
  name = "shop"
}

resource "datadack_api_integration" "web" {
  api_id = datadack_api.shop.id
  url    = "https://example.com"
}

resource "datadack_api_route" "pets" {
  api_id         = datadack_api.shop.id
  route_key      = "GET /pets"
  integration_id = datadack_api_integration.web.id
}

resource "datadack_api_deployment" "v1" {
  api_id = datadack_api.shop.id

  # Deploys again when the route or its integration changes.
  triggers = {
    routes = sha1(jsonencode([datadack_api_route.pets, datadack_api_integration.web]))
  }

  lifecycle {
    create_before_destroy = true
  }
}

resource "datadack_api_stage" "v1" {
  api_id        = datadack_api.shop.id
  name          = "v1"
  deployment_id = datadack_api_deployment.v1.id
}
