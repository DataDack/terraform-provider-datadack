data "datadack_user" "asha" {
  email = "asha@example.com"
}

resource "datadack_iam_role" "deployer" {
  name        = "deployer"
  description = "Deploys the shop"
}

resource "datadack_iam_role_assignment" "asha" {
  user_id = data.datadack_user.asha.id
  role_id = datadack_iam_role.deployer.id
}
