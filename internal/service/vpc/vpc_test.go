package vpc_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/DataDack/datadack-go/datadacktest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	pt "github.com/DataDack/terraform-provider-datadack/internal/providertest"
)

func TestVPC(t *testing.T) {
	s := datadacktest.New(t)
	const name = "datadack_vpc.main"
	pt.Run(t, s,
		resource.TestStep{Config: pt.VPC, Check: pt.All(
			pt.Value(name, "name", "shop"), pt.Value(name, "enable_dns", "true"), resource.TestCheckNoResourceAttr(name, "resource_group_id"))},
		resource.TestStep{ResourceName: name, ImportState: true, ImportStateVerify: true},
		resource.TestStep{
			Config: `resource "datadack_vpc" "main" {
				name = "store"
				cidr = "10.0.0.0/16"
				region = "ap-south-3"
				enable_dns = false
				resource_group_id = "0d000000-0000-7000-8000-000000000001"
			}`,
			ConfigPlanChecks: pt.Will(name, plancheck.ResourceActionUpdate),
			Check:            pt.All(pt.Value(name, "name", "store"), pt.Value(name, "enable_dns", "false")),
		},
		resource.TestStep{
			Config: `resource "datadack_vpc" "main" {
				cidr = "10.1.0.0/16"
				region = "ap-south-3"
				enable_dns = false
			}`,
			ConfigPlanChecks: pt.Will(name, plancheck.ResourceActionDestroyBeforeCreate),
			Check:            pt.All(pt.Value(name, "cidr", "10.1.0.0/16"), pt.Value(name, "enable_dns", "false"), resource.TestCheckResourceAttrSet(name, "name")),
		},
	)
}

// A read that fails must never look like a deletion: Terraform would create
// everything a second time.
func TestFailedReadIsNotADeletion(t *testing.T) {
	s := datadacktest.New(t)
	pt.Run(t, s,
		resource.TestStep{Config: pt.VPC},
		resource.TestStep{Config: pt.VPC, ExpectError: pt.Matches("Could not read the VPC"), PreConfig: func() {
			s.Inject(datadacktest.Fault{Method: "GET", Path: "/api/v1/vpc/networks/", Status: 404, Message: "the service could not complete this request (ref 1)"})
		}},
		resource.TestStep{Config: pt.VPC, ConfigPlanChecks: pt.Will("datadack_vpc.main", plancheck.ResourceActionNoop)},
	)
}

// A VPC that DataDack could not finish stays in the state, so the next apply
// replaces it instead of leaving it behind.
func TestFailedVPCIsReplaced(t *testing.T) {
	s := datadacktest.New(t)
	s.FailProvisioning("no capacity")
	pt.Run(t, s,
		resource.TestStep{Config: pt.VPC, ExpectError: pt.Matches("no capacity")},
		resource.TestStep{Config: pt.VPC, PreConfig: func() { s.FailProvisioning("") },
			ConfigPlanChecks: pt.Will("datadack_vpc.main", plancheck.ResourceActionDestroyBeforeCreate),
			Check: func(*terraform.State) error {
				if n := len(s.All("vpc")); n != 1 {
					return fmt.Errorf("%d VPCs", n)
				}
				return nil
			}},
	)
}

func TestVPCWithOtherThingsIsNotDeleted(t *testing.T) {
	s := datadacktest.New(t)
	var manual string
	pt.Run(t, s,
		resource.TestStep{Config: pt.VPC},
		resource.TestStep{Config: pt.VPC, Destroy: true, ExpectError: pt.Matches("security group made-by-hand"), PreConfig: func() {
			manual = s.Put("group", datadacktest.Object{"vpc_id": s.All("vpc")[0]["id"], "name": "made-by-hand"})
			s.Requests()
		}},
		resource.TestStep{Config: pt.VPC, PreConfig: func() {
			if slices.ContainsFunc(s.Requests(), func(r string) bool { return strings.HasPrefix(r, "DELETE") }) {
				t.Error("a delete was sent")
			}
			s.Drop("group", manual)
		}},
	)
}
