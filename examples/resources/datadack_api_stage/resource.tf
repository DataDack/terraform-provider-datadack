resource "datadack_api" "shop" {
  name = "shop"
}

# The stage that the API came with.
resource "datadack_api_stage" "default" {
  api_id = datadack_api.shop.id
  name   = "$default"

  throttle = {
    rate  = 50
    burst = 100
  }
}

# Answers at <endpoint>/test/…
resource "datadack_api_stage" "test" {
  api_id = datadack_api.shop.id
  name   = "test"

  variables = {
    host = "test.example.com"
  }
}

resource "datadack_api_integration" "web" {
  api_id = datadack_api.shop.id
  url    = "https://$${stageVariables.host}"
}
