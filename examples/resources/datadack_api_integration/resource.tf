resource "datadack_function" "orders" {
  name    = "orders"
  runtime = "nodejs24.x"
  handler = "index.handler"
  files = {
    "index.mjs" = <<-EOT
      export const handler = async () => ({ statusCode: 200, body: "[]" })
    EOT
  }
}

resource "datadack_api" "shop" {
  name = "shop"
}

resource "datadack_api_integration" "orders" {
  api_id        = datadack_api.shop.id
  function_name = datadack_function.orders.name
}

# Another web server. The path of the request is kept.
resource "datadack_api_integration" "web" {
  api_id = datadack_api.shop.id
  url    = "https://example.com"
}
