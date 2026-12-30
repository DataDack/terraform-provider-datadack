package vpc_test

import (
	"testing"

	"github.com/DataDack/datadack-go/datadacktest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"

	pt "github.com/DataDack/terraform-provider-datadack/internal/providertest"
)

func peered(fields string) string {
	return pt.VPC + `
resource "datadack_vpc" "other" {
  name   = "tools"
  cidr   = "10.1.0.0/16"
  region = "ap-south-3"
}
resource "datadack_vpc_peering" "one" {
  vpc_id      = datadack_vpc.main.id
  peer_vpc_id = datadack_vpc.other.id
  ` + fields + "\n}\n"
}

func TestVPCPeering(t *testing.T) {
	const name = "datadack_vpc_peering.one"
	pt.Run(t, datadacktest.New(t),
		resource.TestStep{Config: peered(""), Check: pt.All(pt.Value(name, "status", "pending_acceptance"), resource.TestCheckNoResourceAttr(name, "approval_code"))},
		resource.TestStep{ResourceName: name, ImportState: true, ImportStateVerify: true},
		resource.TestStep{Config: peered("auto_accept = true"), ConfigPlanChecks: pt.Will(name, plancheck.ResourceActionUpdate), Check: pt.Value(name, "status", "active")},
		resource.TestStep{Config: peered("auto_accept = true\nname = \"tools\""), ConfigPlanChecks: pt.Will(name, plancheck.ResourceActionDestroyBeforeCreate),
			Check: pt.All(pt.Value(name, "status", "active"), pt.Value(name, "name", "tools"))},
	)
}

func TestVPCPeeringWithAnotherAccount(t *testing.T) {
	const name, accepter = "datadack_vpc_peering.one", "datadack_vpc_peering_accepter.one"
	config := pt.VPC + `
resource "datadack_vpc_peering" "one" {
  vpc_id      = datadack_vpc.main.id
  peer_vpc_id = "0a000000-0000-7000-8000-0000000000ff"
}
resource "datadack_vpc_peering_accepter" "one" {
  approval_code = datadack_vpc_peering.one.approval_code
}
`
	pt.Run(t, datadacktest.New(t),
		resource.TestStep{Config: config, Check: pt.All(resource.TestCheckResourceAttrSet(name, "approval_code"), pt.Value(accepter, "status", "active"),
			resource.TestCheckResourceAttrPair(accepter, "peer_vpc_id", "datadack_vpc.main", "id"))},
		resource.TestStep{ResourceName: accepter, ImportState: true, ImportStateVerify: true, ImportStateVerifyIgnore: []string{"approval_code"}},
	)
}
