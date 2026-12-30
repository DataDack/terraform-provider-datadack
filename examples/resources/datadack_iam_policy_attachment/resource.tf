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

resource "datadack_iam_group" "developers" {
  name = "developers"
}

resource "datadack_iam_policy_attachment" "developers" {
  policy_id = datadack_iam_policy.deploy.id
  group_id  = datadack_iam_group.developers.id
}
