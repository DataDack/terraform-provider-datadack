data "datadack_user" "asha" {
  email = "asha@example.com"
}

resource "datadack_iam_group" "developers" {
  name = "developers"
}

resource "datadack_iam_group_membership" "asha" {
  group_id = datadack_iam_group.developers.id
  user_id  = data.datadack_user.asha.id
}
