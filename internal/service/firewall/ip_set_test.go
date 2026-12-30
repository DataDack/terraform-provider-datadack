package firewall_test

import (
	"testing"

	"github.com/DataDack/datadack-go/datadacktest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"

	pt "github.com/DataDack/terraform-provider-datadack/internal/providertest"
)

func offices(fields, entries string) string {
	return `
resource "datadack_ip_set" "offices" {
  name       = "offices"
  ip_version = "ipv4"
  ` + fields + `
  ` + entries + `
}
`
}

func TestIPSet(t *testing.T) {
	s := datadacktest.New(t)
	const name = "datadack_ip_set.offices"
	entry := func(cidr, comment string) map[string]string {
		return map[string]string{"cidr": cidr, "comment": comment}
	}
	pt.Run(t, s,
		resource.TestStep{Config: offices("", ""), Check: resource.TestCheckNoResourceAttr(name, "entries.#")},
		resource.TestStep{Config: offices(`description = "Ours"`, `entries = [{ cidr = "192.0.2.0/24", comment = "Pune" }, { cidr = "198.51.100.7/32" }]`),
			ConfigPlanChecks: pt.Will(name, plancheck.ResourceActionUpdate), Check: pt.All(pt.Value(name, "entries.#", "2"), pt.Value(name, "description", "Ours"))},
		resource.TestStep{ResourceName: name, ImportState: true, ImportStateVerify: true},
		// One gets another comment, one goes and one is new.
		resource.TestStep{Config: offices("", `entries = [{ cidr = "192.0.2.0/24", comment = "Delhi" }, { cidr = "203.0.113.0/24" }]`), Check: pt.All(pt.Value(name, "entries.#", "2"),
			resource.TestCheckTypeSetElemNestedAttrs(name, "entries.*", entry("192.0.2.0/24", "Delhi")), resource.TestCheckTypeSetElemNestedAttrs(name, "entries.*", map[string]string{"cidr": "203.0.113.0/24"}))},
		// What somebody added in the console is taken out again.
		resource.TestStep{Config: offices("", `entries = [{ cidr = "192.0.2.0/24", comment = "Delhi" }]`), PreConfig: func() {
			s.Put("ipentry", datadacktest.Object{"ip_set_id": pt.Only(t, s, "ipset"), "cidr": "10.9.0.0/16", "comment": ""})
		}, Check: pt.Value(name, "entries.#", "1")},
		resource.TestStep{Config: offices("", ""), Check: resource.TestCheckNoResourceAttr(name, "entries.#")},
	)
}

func TestIPSetInARule(t *testing.T) {
	pt.Run(t, datadacktest.New(t),
		resource.TestStep{Config: offices("", `entries = [{ cidr = "192.0.2.0/24" }]`) + pt.Rule(`direction = "inbound"
			protocol = "tcp"
			from_port = 22
			to_port = 22
			ip_set_id = datadack_ip_set.offices.id`), Check: resource.TestCheckResourceAttrPair("datadack_security_group_rule.one", "ip_set_id", "datadack_ip_set.offices", "id")},
		resource.TestStep{Config: offices("", "") + `data "datadack_ip_set" "x" { name = datadack_ip_set.offices.name }
			data "datadack_managed_ip_set" "cdn" { slug = "test-cdn-ipv4" }`,
			Check: pt.All(pt.Value("data.datadack_ip_set.x", "ip_version", "ipv4"), pt.Value("data.datadack_managed_ip_set.cdn", "id", datadacktest.ManagedIPSetID))},
		resource.TestStep{Config: `data "datadack_managed_ip_set" "cdn" { slug = "nope" }`, ExpectError: pt.Matches(`no list with the slug "nope"`)},
	)
}

func TestIPSetMistakes(t *testing.T) {
	for entries, want := range map[string]string{
		`entries = [{ cidr = "2001:db8::/32" }]`:                                                         "Another kind of network",
		`entries = [{ cidr = "192.0.2.1/24" }]`:                                                          "Not a network's first address",
		`entries = [{ cidr = "192.0.2.0/24", comment = "a" }, { cidr = "192.0.2.0/24", comment = "b" }]`: "there twice",
	} {
		t.Run(want, func(t *testing.T) {
			pt.Run(t, datadacktest.New(t), resource.TestStep{Config: offices("", entries), PlanOnly: true, ExpectError: pt.Matches(want)})
		})
	}
}
