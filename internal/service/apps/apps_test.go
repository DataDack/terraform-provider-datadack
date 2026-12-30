package apps_test

import (
	"fmt"
	"testing"

	"github.com/DataDack/datadack-go/datadacktest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	pt "github.com/DataDack/terraform-provider-datadack/internal/providertest"
)

const app = "datadack_app.web"

func web(fields string) string {
	return "resource \"datadack_app\" \"web\" {\n  repository = \"shop-dev/web\"\n" + fields + "\n}\n"
}

const hostname = "resource \"datadack_app_hostname\" \"www\" {\n  app_id = datadack_app.web.id\n  hostname = \"www.example.com\"\n}\n"

func TestApp(t *testing.T) {
	s := datadacktest.New(t)
	full := "name = \"shop\"\nbranch = \"live\"\nframework = \"NextJS\"\nroot_directory = \"apps/web\"\ninstall_command = \"npm ci\"\nbuild_command = \"npm run build\"\noutput_directory = \"out\"\nnode_version = \"24\"\nsubdomain = \"shop\"\nenvironment = { A = \"1\", B = \"2\" }"
	env := func(want string) resource.TestCheckFunc {
		return func(*terraform.State) error {
			if got := fmt.Sprint(s.All("app")[0]["env"]); got != want {
				t.Errorf("the variables are %s, not %s", got, want)
			}
			return nil
		}
	}
	id := func() string { return pt.Only(t, s, "app") }
	pt.Run(t, s,
		resource.TestStep{Config: web(full), Check: pt.All(pt.Value(app, "url", "https://shop.apps.example.com"), pt.Value(app, "setup_pull_request_url", "https://github.com/shop-dev/web/pull/1"), env("map[A:1 B:2]"))},
		resource.TestStep{ResourceName: app, ImportState: true, ImportStateVerify: true, ImportStateVerifyIgnore: []string{"environment", "framework"}},
		resource.TestStep{Config: web("name = \"shop\"\nframework = \"NextJS\"\nsubdomain = \"store\"\nenvironment = { A = \"1\", B = \"3\" }"), ConfigPlanChecks: pt.Will(app, plancheck.ResourceActionUpdate),
			Check: pt.All(pt.Value(app, "url", "https://store.apps.example.com"), pt.Value(app, "branch", "live"), resource.TestCheckNoResourceAttr(app, "build_command"), env("map[A:1 B:3]"))},
		// Somebody added one variable and removed another in the console.
		resource.TestStep{PreConfig: func() { s.Change("app", id(), datadacktest.Object{"env": map[string]string{"A": "1", "X": "9"}}) },
			Config: web("framework = \"NextJS\"\nenvironment = { A = \"1\", B = \"3\" }"), ConfigPlanChecks: pt.Will(app, plancheck.ResourceActionUpdate), Check: env("map[A:1 B:3]")},
		// What the configuration does not name is somebody else's.
		resource.TestStep{Config: web("framework = \"NextJS\""), Check: env("map[A:1 B:3]")},
		resource.TestStep{Config: web("framework = \"NextJS\"\nbuild_command = \"make\""), ConfigPlanChecks: pt.Will(app, plancheck.ResourceActionUpdate), Check: env("map[A:1 B:3]")},
		resource.TestStep{PreConfig: func() { s.Drop("app", id()) }, Config: web(""), ConfigPlanChecks: pt.Will(app, plancheck.ResourceActionCreate)},
		resource.TestStep{Config: web("framework = \"astro\""), ConfigPlanChecks: pt.Will(app, plancheck.ResourceActionReplace)},
	)
}

func TestAppThatCannotBeMade(t *testing.T) {
	s := datadacktest.New(t)
	pt.Run(t, s,
		resource.TestStep{Config: `resource "datadack_app" "web" { repository = "web" }`, ExpectError: pt.Matches("must be like owner/name")},
		resource.TestStep{Config: `resource "datadack_app" "web" { repository = "stranger/web" }`, ExpectError: pt.Matches(`no GitHub connection to "stranger"`)},
		resource.TestStep{Config: `resource "datadack_app" "web" { repository = "left/web" }`, ExpectError: pt.Matches(`no GitHub connection to "left"`)},
		resource.TestStep{Config: `resource "datadack_app" "web" { repository = "shop-dev/missing" }`, ExpectError: pt.Matches("not accessible")},
	)
}

func TestHostname(t *testing.T) {
	s := datadacktest.New(t)
	const name, wait = "datadack_app_hostname.www", "datadack_app_hostname_verification.www"
	verified := web("") + hostname + "resource \"datadack_app_hostname_verification\" \"www\" {\n  hostname = datadack_app_hostname.www.hostname\n}\n"
	pt.Run(t, s,
		resource.TestStep{Config: web("") + hostname, Check: pt.All(resource.TestCheckResourceAttrSet(name, "cname_target"), pt.Value(name, "verification_record_name", "_dd-challenge.www.example.com"))},
		resource.TestStep{ResourceName: name, ImportState: true, ImportStateId: "www.example.com", ImportStateVerify: true, ImportStateVerifyIdentifierAttribute: "hostname"},
		resource.TestStep{Config: verified, Check: func(*terraform.State) error {
			if got := s.All("apphostname")[0]["status"]; got != "active" {
				t.Errorf("it is %v", got)
			}
			return nil
		}},
		resource.TestStep{ResourceName: wait, ImportState: true, ImportStateId: "www.example.com", ImportStateVerify: true, ImportStateVerifyIdentifierAttribute: "hostname"},
		// Somebody gave it up in the console.
		resource.TestStep{PreConfig: func() { s.Drop("apphostname", "www.example.com") }, Config: verified, ConfigPlanChecks: pt.Will(name, plancheck.ResourceActionCreate)},
	)
}

func TestHostnameOfAnAppThatWasNeverDeployed(t *testing.T) {
	s := datadacktest.New(t)
	pt.Run(t, s,
		resource.TestStep{Config: web("")},
		resource.TestStep{PreConfig: func() { s.Change("app", pt.Only(t, s, "app"), datadacktest.Object{"served": false}) }, Config: web("") + hostname, ExpectError: pt.Matches("deploy the app once")},
	)
}

func TestCertificate(t *testing.T) {
	s := datadacktest.New(t)
	const name = "datadack_certificate.www"
	first, firstKey := pt.Certificate(t, "www.example.com")
	second, secondKey := pt.Certificate(t, "www.example.com")
	with := func(certificate, key, more string) string {
		return web("") + hostname + fmt.Sprintf("resource \"datadack_certificate\" \"www\" {\n certificate = <<-EOT\n%s\nEOT\n private_key = <<-EOT\n%s\nEOT\n%s\n depends_on = [datadack_app_hostname.www]\n lifecycle {\n  create_before_destroy = true\n }\n}\n", certificate, key, more)
	}
	var id string
	same := func(want bool) resource.TestCheckFunc {
		return func(*terraform.State) error {
			now := pt.Only(t, s, "certificate")
			if (now == id) != want {
				t.Errorf("the certificate is %s and was %s", now, id)
			}
			id = now
			return nil
		}
	}
	pt.Run(t, s,
		resource.TestStep{Config: with(first, secondKey, ""), ExpectError: pt.Matches("does not belong to this certificate")},
		resource.TestStep{Config: with(first, firstKey, ""), Check: pt.All(same(false), pt.Value(name, "names.0", "www.example.com"))},
		resource.TestStep{ResourceName: name, ImportState: true, ImportStateVerify: true, ImportStateVerifyIgnore: []string{"certificate", "private_key"}},
		// The same one with its chain, or written in another way, stays.
		resource.TestStep{Config: with(first, firstKey, "chain = <<-EOT\n"+second+"EOT"), ConfigPlanChecks: pt.Will(name, plancheck.ResourceActionUpdate), Check: same(true)},
		resource.TestStep{Config: with("\n"+first, firstKey, ""), ConfigPlanChecks: pt.Will(name, plancheck.ResourceActionUpdate), Check: same(true)},
		resource.TestStep{Config: with(second, secondKey, ""), ConfigPlanChecks: pt.Will(name, plancheck.ResourceActionCreateBeforeDestroy), Check: same(false)},
	)
}
