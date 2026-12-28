package vpc_test

import (
	"testing"

	"github.com/DataDack/datadack-go/datadacktest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"

	pt "github.com/DataDack/terraform-provider-datadack/internal/providertest"
)

func TestSubnet(t *testing.T) {
	s := datadacktest.New(t)
	const name = "datadack_subnet.front"
	subnet := func(fields string) string {
		return pt.VPC + `resource "datadack_subnet" "front" {
			vpc_id = datadack_vpc.main.id
			cidr   = "10.0.1.0/24"
			` + fields + "\n}\n"
	}
	pt.Run(t, s,
		resource.TestStep{Config: subnet(`availability_zone = "mars-1"`), ExpectError: pt.Matches("there are: ap-south-3a, ap-south-3b")},
		resource.TestStep{Config: subnet(`availability_zone = "ap-south-3a"`), Check: pt.All(
			pt.Value(name, "is_public", "false"), pt.Value(name, "region", "ap-south-3"), pt.Value(name, "gateway_ip", "10.0.1.1"))},
		resource.TestStep{ResourceName: name, ImportState: true, ImportStateVerify: true},
		resource.TestStep{Config: subnet("availability_zone = \"ap-south-3a\"\nname = \"front\""),
			ConfigPlanChecks: pt.Will(name, plancheck.ResourceActionUpdate), Check: pt.Value(name, "name", "front")},
		resource.TestStep{Config: subnet("availability_zone = \"ap-south-3b\"\nname = \"front\"\nis_public = true"),
			ConfigPlanChecks: pt.Will(name, plancheck.ResourceActionDestroyBeforeCreate), Check: pt.Value(name, "is_public", "true")},
	)
}
