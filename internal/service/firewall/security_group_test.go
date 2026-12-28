package firewall_test

import (
	"fmt"
	"testing"

	"github.com/DataDack/datadack-go/datadacktest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	pt "github.com/DataDack/terraform-provider-datadack/internal/providertest"
)

func TestSecurityGroup(t *testing.T) {
	s := datadacktest.New(t)
	const name = "datadack_security_group.web"
	group := func(fields string) string {
		return "resource \"datadack_security_group\" \"web\" {\n" + fields + "\n}\n"
	}
	pt.Run(t, s,
		resource.TestStep{Config: group(`name = "web"`), Check: func(*terraform.State) error {
			if rules := s.All("rule"); len(rules) > 0 {
				return fmt.Errorf("a new group should have no rules: %v", rules)
			}
			return nil
		}},
		resource.TestStep{ResourceName: name, ImportState: true, ImportStateVerify: true},
		resource.TestStep{Config: group("name = \"front\"\ndescription = \"Web servers\""),
			ConfigPlanChecks: pt.Will(name, plancheck.ResourceActionUpdate), Check: pt.Value(name, "description", "Web servers")},
		resource.TestStep{Config: group(`name = "front"`), Check: pt.Value(name, "description", "Web servers")},
		resource.TestStep{Config: pt.VPC + group("name = \"front\"\nvpc_id = datadack_vpc.main.id"),
			ConfigPlanChecks: pt.Will(name, plancheck.ResourceActionDestroyBeforeCreate)},
	)
}
