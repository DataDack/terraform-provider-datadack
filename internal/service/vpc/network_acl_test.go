package vpc_test

import (
	"testing"

	"github.com/DataDack/datadack-go/datadacktest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	pt "github.com/DataDack/terraform-provider-datadack/internal/providertest"
)

// guarded is a subnet with a network ACL that has one rule with these fields.
func guarded(vpcFields, rule string) string {
	return `
resource "datadack_vpc" "main" {
  name   = "shop"
  cidr   = "10.0.0.0/16"
  region = "ap-south-3"
  ` + vpcFields + `
}
resource "datadack_subnet" "app" {
  name              = "app"
  vpc_id            = datadack_vpc.main.id
  cidr              = "10.0.1.0/24"
  availability_zone = "ap-south-3a"
}
resource "datadack_network_acl" "edge" {
  name   = "edge"
  vpc_id = datadack_vpc.main.id
}
resource "datadack_network_acl_rule" "one" {
  network_acl_id = datadack_network_acl.edge.id
  direction      = "inbound"
  action         = "allow"
  cidr           = "0.0.0.0/0"
  ` + rule + `
}
resource "datadack_network_acl_association" "app" {
  network_acl_id = datadack_network_acl.edge.id
  subnet_id      = datadack_subnet.app.id
  depends_on     = [datadack_network_acl_rule.one]
}
`
}

const aclsOn = "enable_network_acls = true"

func pair(a, b, field string) resource.ImportStateIdFunc {
	return func(s *terraform.State) (string, error) {
		return s.RootModule().Resources[a].Primary.ID + "/" + s.RootModule().Resources[b].Primary.Attributes[field], nil
	}
}

func TestNetworkACL(t *testing.T) {
	s := datadacktest.New(t)
	const rule = "datadack_network_acl_rule.one"
	https := "rule_number = 100\nprotocol = \"tcp\"\nfrom_port = 443\nto_port = 443"
	pt.Run(t, s,
		resource.TestStep{Config: guarded(aclsOn, https), Check: pt.All(pt.Value(rule, "from_port", "443"), pt.Value("datadack_vpc.main", "enable_network_acls", "true"))},
		resource.TestStep{ResourceName: "datadack_network_acl.edge", ImportState: true, ImportStateVerify: true},
		resource.TestStep{ResourceName: rule, ImportState: true, ImportStateVerify: true, ImportStateIdFunc: pair("datadack_network_acl.edge", rule, "id")},
		resource.TestStep{ResourceName: "datadack_network_acl_association.app", ImportState: true, ImportStateVerify: true, ImportStateIdFunc: pair("datadack_network_acl.edge", "datadack_subnet.app", "id")},
		resource.TestStep{Config: guarded(aclsOn, "rule_number = 100"), ConfigPlanChecks: pt.Will(rule, plancheck.ResourceActionDestroyBeforeCreate),
			Check: pt.All(pt.Value(rule, "protocol", "all"), resource.TestCheckNoResourceAttr(rule, "from_port"))},
	)
}

func TestNetworkACLRuleMistakes(t *testing.T) {
	for fields, want := range map[string]string{
		"rule_number = 0": "between 1 and 32766",
		"rule_number = 1\nfrom_port = 80\nto_port = 80":                     "protocol that has them",
		"rule_number = 1\nprotocol = \"tcp\"\nto_port = 80":                 "from_port",
		"rule_number = 1\nprotocol = \"tcp\"\nfrom_port = 90\nto_port = 80": "Not a range of ports",
	} {
		t.Run(want, func(t *testing.T) {
			pt.Run(t, datadacktest.New(t), resource.TestStep{Config: guarded(aclsOn, fields), PlanOnly: true, ExpectError: pt.Matches(want)})
		})
	}
}

func TestNetworkACLsSwitch(t *testing.T) {
	s := datadacktest.New(t)
	const name = "datadack_vpc.main"
	with := func(fields string) string {
		return `resource "datadack_vpc" "main" {
			name = "shop"
			cidr = "10.0.0.0/16"
			region = "ap-south-3"
			` + fields + "\n}"
	}
	var vm string
	pt.Run(t, s,
		resource.TestStep{Config: with(""), Check: pt.Value(name, "enable_network_acls", "false")},
		// A VM without a security group would be left open.
		resource.TestStep{Config: with(aclsOn), ExpectError: pt.Matches("unfiltered"), PreConfig: func() {
			vm = s.Put("vm", datadacktest.Object{"name": "open", "vpc_id": pt.Only(t, s, "vpc")})
		}},
		resource.TestStep{Config: with(aclsOn), PreConfig: func() { s.Drop("vm", vm) }, Check: pt.Value(name, "enable_network_acls", "true")},
		// Leaving the line out keeps what is set, also when it was set in the
		// console.
		resource.TestStep{Config: with(""), ConfigPlanChecks: pt.Will(name, plancheck.ResourceActionNoop)},
		resource.TestStep{Config: with("enable_network_acls = false"), Check: pt.Value(name, "enable_network_acls", "false")},
	)
}
