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

func TestSecurityGroupRule(t *testing.T) {
	s := datadacktest.New(t)
	const name = "datadack_security_group_rule.one"
	importID := func(st *terraform.State) (string, error) {
		a := st.RootModule().Resources[name].Primary.Attributes
		return a["security_group_id"] + "/" + a["id"], nil
	}
	var id string
	same := func(st *terraform.State) error {
		got := st.RootModule().Resources[name].Primary.ID
		if id == "" {
			id = got
		}
		if got != id {
			return fmt.Errorf("the rule was replaced: %s, then %s", id, got)
		}
		return nil
	}
	imported := resource.TestStep{ResourceName: name, ImportState: true, ImportStateVerify: true, ImportStateIdFunc: importID}
	change := func(fields string, checks ...resource.TestCheckFunc) resource.TestStep {
		return resource.TestStep{Config: pt.Rule(fields), ConfigPlanChecks: pt.Will(name, plancheck.ResourceActionUpdate),
			Check: pt.All(append(checks, same)...)}
	}
	pt.Run(t, s,
		resource.TestStep{Config: pt.Rule(`direction = "inbound"
			protocol = "tcp"
			from_port = 443
			to_port = 443
			cidr = "0.0.0.0/0"`), Check: pt.All(pt.Value(name, "action", "allow"), same)},
		imported,
		change(`direction = "inbound"
			protocol = "icmp"
			icmp_type = 8
			cidr = "2001:db8::/32"
			action = "deny"
			description = "Ping"`, pt.Value(name, "icmp_type", "8"), resource.TestCheckNoResourceAttr(name, "from_port")),
		imported,
		change(`direction = "inbound"
			protocol = "icmp"
			referenced_security_group_id = datadack_security_group.web.id`,
			resource.TestCheckNoResourceAttr(name, "icmp_type"), resource.TestCheckNoResourceAttr(name, "cidr"), pt.Value(name, "description", "")),
		imported,
		change(`direction = "outbound"
			protocol = "all"
			ip_set_id = "0e000000-0000-7000-8000-000000000001"`, resource.TestCheckNoResourceAttr(name, "referenced_security_group_id")),
		imported,
		resource.TestStep{ResourceName: name, ImportState: true, ImportStateId: "only-one-id", ExpectError: pt.Matches("<security_group_id>/<rule_id>")},
	)
}

func TestDuplicateRuleNamesTheImport(t *testing.T) {
	s := datadacktest.New(t)
	fields := `direction = "inbound"
		protocol = "all"
		cidr = "10.0.0.0/8"`
	pt.Run(t, s, resource.TestStep{ExpectError: pt.Matches("import it with the id"), Config: pt.Rule(fields) + `
		resource "datadack_security_group_rule" "two" {
			security_group_id = datadack_security_group_rule.one.security_group_id
			` + fields + "\n}\n"})
}
