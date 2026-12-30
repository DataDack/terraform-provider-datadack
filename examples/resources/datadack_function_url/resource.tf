resource "datadack_function" "hello" {
  name            = "hello"
  runtime         = "nodejs24.x"
  handler         = "index.handler"
  timeout_seconds = 10

  # Longer code is better kept in a file: file("${path.module}/index.mjs")
  files = {
    "index.mjs" = <<-EOT
      export const handler = async () => ({
        statusCode: 200,
        body: process.env.GREETING,
      });
    EOT
  }

  environment = {
    GREETING = "Hello"
  }
}

# Anyone on the internet can call it.
resource "datadack_function_url" "hello" {
  function_name = datadack_function.hello.name
  authorization = "none"
}

output "address" {
  value = datadack_function_url.hello.url
}
