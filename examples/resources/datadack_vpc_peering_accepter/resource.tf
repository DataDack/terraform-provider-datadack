resource "datadack_vpc" "main" {
  name   = "shop"
  cidr   = "10.0.0.0/16"
  region = "ap-south-3"
}

# In the account that asks. The other VPC belongs to another account.
resource "datadack_vpc_peering" "partner" {
  vpc_id      = datadack_vpc.main.id
  peer_vpc_id = "0193b1c2-0000-7000-8000-00000000000f"
}

# In the other account. Use a provider with that account for it, or hand over
# the code and accept with it there.
resource "datadack_vpc_peering_accepter" "partner" {
  approval_code = datadack_vpc_peering.partner.approval_code
}
