data "datadack_user" "asha" {
  email = "asha@example.com"
}

resource "datadack_access_key" "ci" {
  user_id    = data.datadack_user.asha.id
  name       = "ci"
  scopes     = ["vm:instances:list", "vm:instances:get"]
  expires_at = "2027-06-30T00:00:00Z"
}

# Shown only when it is asked for: terraform output -raw ci_key
output "ci_key" {
  value     = datadack_access_key.ci.secret_access_key
  sensitive = true
}
