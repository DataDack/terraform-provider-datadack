package domains_test

import (
	"testing"

	"github.com/DataDack/datadack-go/datadacktest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"

	pt "github.com/DataDack/terraform-provider-datadack/internal/providertest"
)

const domain = `
resource "datadack_domain" "main" {
  name = "example.com"
}
`

func verified(fields string) string {
	return domain + "resource \"datadack_domain_verification\" \"main\" {\n  domain = datadack_domain.main.name\n" + fields + "\n}\n"
}

func TestDomain(t *testing.T) {
	const name, check = "datadack_domain.main", "datadack_domain_verification.main"
	s := datadacktest.New(t)
	pt.Run(t, s,
		resource.TestStep{Config: domain, Check: pt.All(pt.Value(name, "id", "example.com"), pt.Value(name, "status", "pending"), pt.Value(name, "verification_record_type", "TXT"),
			pt.Value(name, "verification_record_name", "_dd-challenge.example.com"), resource.TestCheckResourceAttrSet(name, "cname_target"), resource.TestCheckResourceAttrSet(name, "ip_address"))},
		resource.TestStep{ResourceName: name, ImportState: true, ImportStateVerify: true},
		resource.TestStep{Config: verified(""), ConfigPlanChecks: pt.Will(name, plancheck.ResourceActionNoop)},
		resource.TestStep{ResourceName: check, ImportState: true, ImportStateVerify: true},
		// Somebody removed the domain and added it again: it must be verified again.
		resource.TestStep{PreConfig: func() { s.Change("domain", pt.Only(t, s, "domain"), datadacktest.Object{"status": "pending"}) }, Config: verified(""),
			ConfigPlanChecks: pt.Will(check, plancheck.ResourceActionCreate)},
	)
}

func TestDomainWithoutItsRecord(t *testing.T) {
	s := datadacktest.New(t)
	s.FailProvisioning("no TXT record was found")
	pt.Run(t, s, resource.TestStep{Config: verified("timeouts = { create = \"1s\" }"), ExpectError: pt.Matches("no TXT record was found")})
}

func TestDomainThatIsThere(t *testing.T) {
	s := datadacktest.New(t)
	id := s.Put("domain", datadacktest.Object{"domain": "example.com", "status": "verified", "hostnames": []datadacktest.Object{}, "verification": datadacktest.Object{}, "routing": datadacktest.Object{}})
	pt.Run(t, s,
		resource.TestStep{Config: domain, ExpectError: pt.Matches("already has example.com")},
		resource.TestStep{PreConfig: func() { s.Drop("domain", id) }, Config: domain},
		resource.TestStep{Config: `resource "datadack_domain" "main" { name = "Example.com" }`, PlanOnly: true, ExpectError: pt.Matches("in small letters")},
		resource.TestStep{Config: domain},
	)
}
