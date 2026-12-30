resource "datadack_iam_policy" "deploy" {
  name        = "deploy"
  description = "Starts and stops VMs"

  document = jsonencode({
    Version = "2012-10-17"
    Statement = [{
      Effect   = "Allow"
      Action   = ["vm:instances:list", "vm:instances:get", "vm:instances:start", "vm:instances:stop"]
      Resource = "*"
    }]
  })
}
