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
