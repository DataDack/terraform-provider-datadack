package serverless_test

import (
	"testing"

	"github.com/DataDack/datadack-go/datadacktest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	pt "github.com/DataDack/terraform-provider-datadack/internal/providertest"
)

const name = "datadack_function.hello"

func function(code, fields string) string {
	return "resource \"datadack_function\" \"hello\" {\n  name = \"hello\"\n  runtime = \"nodejs24.x\"\n  handler = \"index.handler\"\n  files = { \"index.mjs\" = \"" + code + "\" }\n" + fields + "\n}\n"
}

func TestFunction(t *testing.T) {
	s := datadacktest.New(t)
	full := "description = \"Says hello\"\nmemory_mb = 256\ntimeout_seconds = 10\nephemeral_storage_mb = 1024\nreserved_concurrency = 5\nenvironment = { A = \"b\" }"
	same := func(field string, want any) resource.TestCheckFunc {
		return func(*terraform.State) error {
			if got := s.All("function")[0][field]; got != want {
				t.Errorf("%s is %v, not %v", field, got, want)
			}
			return nil
		}
	}
	pt.Run(t, s,
		resource.TestStep{Config: function("one", full), Check: pt.All(pt.Value(name, "id", "hello"), pt.Value(name, "memory_mb", "256"), resource.TestCheckResourceAttrSet(name, "code_sha256"))},
		resource.TestStep{ResourceName: name, ImportState: true, ImportStateVerify: true, ImportStateVerifyIgnore: []string{"files"}},
		// The configuration alone does not deploy the code again.
		resource.TestStep{PreConfig: func() { s.Requests() }, Config: function("one", ""), ConfigPlanChecks: pt.Will(name, plancheck.ResourceActionUpdate),
			Check: pt.All(pt.Value(name, "memory_mb", "128"), resource.TestCheckNoResourceAttr(name, "environment"), resource.TestCheckNoResourceAttr(name, "description"), func(*terraform.State) error {
				for _, r := range s.Requests() {
					if r == "POST /v1/functions/source" {
						t.Error("the code was deployed again")
					}
				}
				return nil
			})},
		// New code keeps what is set in the console only.
		resource.TestStep{PreConfig: func() { s.Change("function", "hello", datadacktest.Object{"provisionedConcurrency": 2.0}) }, Config: function("two", full), Check: same("provisionedConcurrency", 2.0)},
		// Somebody deployed other code in the console.
		resource.TestStep{PreConfig: func() {
			s.Change("function", "hello", datadacktest.Object{"codeArtifact": datadacktest.Object{"sha256": "other"}})
		},
			Config: function("two", full), ConfigPlanChecks: pt.Will(name, plancheck.ResourceActionUpdate)},
		resource.TestStep{PreConfig: func() { s.Drop("function", "hello") }, Config: function("two", full), ConfigPlanChecks: pt.Will(name, plancheck.ResourceActionCreate)},
	)
}

// The API would replace a function that Terraform did not make.
func TestFunctionThatIsThere(t *testing.T) {
	s := datadacktest.New(t)
	theirs := datadacktest.Object{"id": "hello", "name": "hello", "packageType": "zip", "codeArtifact": datadacktest.Object{"sha256": "theirs"}}
	s.Put("function", theirs)
	t.Cleanup(func() {
		if rows := s.All("function"); len(rows) != 0 {
			t.Errorf("left %v", rows)
		}
	})
	pt.Run(t, s,
		resource.TestStep{Config: function("one", ""), ExpectError: pt.Matches("exists already")},
		resource.TestStep{PreConfig: func() {
			if o := s.All("function")[0]; o["codeArtifact"].(datadacktest.Object)["sha256"] != "theirs" {
				t.Errorf("it was replaced: %v", o)
			}
			s.Drop("function", "hello")
		}, Config: function("one", "")},
	)
}

const callers = `
resource "datadack_function_url" "hello" {
  function_name = datadack_function.hello.name
  authorization = "signed"
}
resource "datadack_function_schedule" "hello" {
  function_name = datadack_function.hello.name
  name          = "nightly"
  schedule      = "30 4 * * *"
  event         = { job = "clean" }
}
`

func TestCallers(t *testing.T) {
	s := datadacktest.New(t)
	const url, schedule = "datadack_function_url.hello", "datadack_function_schedule.hello"
	pt.Run(t, s,
		resource.TestStep{Config: function("one", "") + callers, Check: pt.Value(url, "url", "https://hello.fn.example.com/")},
		resource.TestStep{ResourceName: url, ImportState: true, ImportStateVerify: true, ImportStateId: "hello/hello.fn.example.com"},
		resource.TestStep{ResourceName: schedule, ImportState: true, ImportStateVerify: true},
		// A new function has no address, and its old schedule is still there.
		resource.TestStep{PreConfig: func() { s.Drop("function", "hello"); s.Drop("functionurl", "hello.fn.example.com") }, Config: function("one", "") + callers,
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
				plancheck.ExpectResourceAction(url, plancheck.ResourceActionCreate), plancheck.ExpectResourceAction(schedule, plancheck.ResourceActionNoop)}}},
		resource.TestStep{PreConfig: func() { s.Drop("functionschedule", pt.Only(t, s, "functionschedule")) }, Config: function("one", "") + callers, ConfigPlanChecks: pt.Will(schedule, plancheck.ResourceActionCreate)},
	)
}

func TestMistakes(t *testing.T) {
	schedule := func(when string) string {
		return "resource \"datadack_function_schedule\" \"x\" {\n  function_name = \"f\"\n  name = \"x\"\n  schedule = \"" + when + "\"\n}\n"
	}
	for config, want := range map[string]string{
		schedule("0 0 1 * *"):                  "must be like rate(5 minutes)",
		schedule("rate(0 minutes)"):            "must be like rate(5 minutes)",
		function("x", "memory_mb = 64"):        "between 128 and 10240",
		function("x", "timeout_seconds = 901"): "between 1 and 900",
	} {
		t.Run(want+config[:20], func(t *testing.T) {
			pt.Run(t, datadacktest.New(t), resource.TestStep{Config: config, PlanOnly: true, ExpectError: pt.Matches(want)})
		})
	}
}
