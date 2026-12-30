resource "datadack_iam_role" "deployer" {
  name        = "deployer"
  description = "Deploys the shop"
}
