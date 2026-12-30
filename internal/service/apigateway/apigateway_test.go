package apigateway_test

import (
	"fmt"
	"testing"

	"github.com/DataDack/datadack-go/datadacktest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	pt "github.com/DataDack/terraform-provider-datadack/internal/providertest"
)

func api(fields string) string {
	return "resource \"datadack_api\" \"shop\" {\n  name = \"shop\"\n" + fields + "\n}\n"
}

func part(kind, name, fields string) string {
	return fmt.Sprintf("resource \"datadack_api_%s\" %q {\n  api_id = datadack_api.shop.id\n%s\n}\n", kind, name, fields)
}

var web = api("") + part("integration", "web", `url = "https://example.com"`)

func imported(name string, fields ...string) resource.TestStep {
	return resource.TestStep{ResourceName: name, ImportState: true, ImportStateVerify: true, ImportStateVerifyIdentifierAttribute: fields[len(fields)-1],
		ImportStateIdFunc: func(s *terraform.State) (string, error) {
			id := ""
			for i, f := range fields {
				if i > 0 {
					id += "/"
				}
				id += s.RootModule().Resources[name].Primary.Attributes[f]
			}
			return id, nil
		}}
}

// has checks a field of the one thing of a kind for which where holds.
func has(t *testing.T, s *datadacktest.Server, kind, where, is, field string, want any) resource.TestCheckFunc {
	return func(*terraform.State) error {
		for _, o := range s.All(kind) {
			if o[where] == is {
				if fmt.Sprint(o[field]) != fmt.Sprint(want) {
					t.Errorf("%s of %s is %v, not %v", field, is, o[field], want)
				}
				return nil
			}
		}
		return fmt.Errorf("no %s %s", kind, is)
	}
}

func TestAPI(t *testing.T) {
	s := datadacktest.New(t)
	const name = "datadack_api.shop"
	full := "description = \"The shop\"\nenabled = false\ncors = {\n allow_origins = [\"*\"]\n allow_methods = [\"GET\"]\n max_age_seconds = 60\n}"
	pt.Run(t, s,
		resource.TestStep{Config: api(full), Check: pt.All(pt.Value(name, "cors.max_age_seconds", "60"), pt.Value(name, "cors.allow_credentials", "false"), resource.TestCheckResourceAttrSet(name, "endpoint"))},
		imported(name, "id"),
		resource.TestStep{Config: api(""), ConfigPlanChecks: pt.Will(name, plancheck.ResourceActionUpdate),
			Check: pt.All(pt.Value(name, "enabled", "true"), resource.TestCheckNoResourceAttr(name, "cors.max_age_seconds"), has(t, s, "api", "name", "shop", "corsConfiguration", nil))},
		// Somebody turned it off in the console, then deleted it.
		resource.TestStep{PreConfig: func() { s.Change("api", pt.Only(t, s, "api"), datadacktest.Object{"disableExecuteApiEndpoint": true}) }, Config: api(""), ConfigPlanChecks: pt.Will(name, plancheck.ResourceActionUpdate)},
		resource.TestStep{PreConfig: func() { s.Drop("apistage", pt.Only(t, s, "apistage")); s.Drop("api", pt.Only(t, s, "api")) }, Config: api(""), ConfigPlanChecks: pt.Will(name, plancheck.ResourceActionCreate)},
	)
}

func TestIntegration(t *testing.T) {
	s := datadacktest.New(t)
	const name = "datadack_api_integration.web"
	with := func(fields string) string { return api("") + part("integration", "web", fields) }
	pt.Run(t, s,
		resource.TestStep{Config: with(""), ExpectError: pt.Matches("one (and only one) of")},
		resource.TestStep{Config: with(`url = "https://example.com/v1"`), ExpectError: pt.Matches("a host without a path")},
		resource.TestStep{Config: with("url = \"https://$${stageVariables.host}\"\ndescription = \"Old\"")},
		imported(name, "api_id", "id"),
		resource.TestStep{Config: with(`function_name = "hello"`), ConfigPlanChecks: pt.Will(name, plancheck.ResourceActionUpdate), Check: pt.All(resource.TestCheckNoResourceAttr(name, "url"), resource.TestCheckNoResourceAttr(name, "description"))},
		// The console writes the function's ARN.
		resource.TestStep{PreConfig: func() {
			s.Change("apiintegration", pt.Only(t, s, "apiintegration"), datadacktest.Object{"integrationUri": "arn:aws:lambda:ap-south-3:1:function:hello"})
		}, Config: with(`function_name = "hello"`), ConfigPlanChecks: pt.Will(name, plancheck.ResourceActionNoop)},
	)
}

func TestRoute(t *testing.T) {
	s := datadacktest.New(t)
	const name = "datadack_api_route.pets"
	jwt := part("authorizer", "login", "name = \"login\"\njwt = {\n issuer = \"https://login.example.com\"\n audience = [\"shop\"]\n}")
	ask := part("authorizer", "ask", "name = \"ask\"\nfunction_name = \"check\"\nidentity_sources = [\"$request.querystring.token\"]")
	with := func(fields string) string {
		return web + jwt + ask + part("route", "pets", "integration_id = datadack_api_integration.web.id\n"+fields)
	}
	kind := func(want string) resource.TestCheckFunc {
		return func(*terraform.State) error {
			if got := s.All("apiroute")[0]["authorizationType"]; got != want {
				t.Errorf("got %v, not %v", got, want)
			}
			return nil
		}
	}
	pt.Run(t, s,
		resource.TestStep{Config: with(`route_key = "get pets"`), ExpectError: pt.Matches("a method in capitals")},
		resource.TestStep{Config: with("route_key = \"GET /pets\"\nauthorization = \"authorizer\""), ExpectError: pt.Matches("go together")},
		resource.TestStep{Config: with("route_key = \"GET /pets\"\nauthorizer_id = datadack_api_authorizer.login.id"), ExpectError: pt.Matches("go together")},
		resource.TestStep{Config: with("route_key = \"GET /pets\"\nscopes = [\"a\"]"), ExpectError: pt.Matches("scopes need an authorizer")},
		resource.TestStep{Config: with("route_key = \"GET /pets/{id}\"\nauthorization = \"authorizer\"\nauthorizer_id = datadack_api_authorizer.login.id\nscopes = [\"read\"]\napi_key_required = true"), Check: kind("JWT")},
		imported(name, "api_id", "id"),
		imported("datadack_api_authorizer.login", "api_id", "id"),
		imported("datadack_api_authorizer.ask", "api_id", "id"),
		resource.TestStep{Config: with("route_key = \"GET /pets/{id}\"\nauthorization = \"authorizer\"\nauthorizer_id = datadack_api_authorizer.ask.id"), ConfigPlanChecks: pt.Will(name, plancheck.ResourceActionUpdate), Check: kind("CUSTOM")},
		resource.TestStep{Config: with("route_key = \"$default\"\nauthorization = \"signed\""), ConfigPlanChecks: pt.Will(name, plancheck.ResourceActionUpdate), Check: kind("AWS_IAM")},
		resource.TestStep{Config: with(`route_key = "$default"`), Check: kind("NONE")},
		resource.TestStep{Config: with(`route_key = "$default"`) + part("route", "twice", "route_key = \"$default\"\nintegration_id = datadack_api_integration.web.id"), ExpectError: pt.Matches("already exists")},
	)
}

func TestAuthorizerBecomesAnother(t *testing.T) {
	s := datadacktest.New(t)
	const name = "datadack_api_authorizer.one"
	jwt := func(n string) string {
		return api("") + part("authorizer", "one", fmt.Sprintf("name = %q\njwt = {\n issuer = \"https://login.example.com\"\n audience = [\"shop\"]\n}", n))
	}
	pt.Run(t, s,
		resource.TestStep{Config: jwt("one"), Check: pt.Value(name, "identity_sources.0", "$request.header.Authorization")},
		resource.TestStep{Config: jwt("two"), ConfigPlanChecks: pt.Will(name, plancheck.ResourceActionUpdate)},
		resource.TestStep{Config: api("") + part("authorizer", "one", "name = \"two\"\nfunction_name = \"check\""), ConfigPlanChecks: pt.Will(name, plancheck.ResourceActionReplace)},
	)
}

func TestStages(t *testing.T) {
	s := datadacktest.New(t)
	const name, first = "datadack_api_stage.v1", "datadack_api_stage.default"
	config := func(trigger, more string) string {
		return web + part("deployment", "v1", "triggers = { v = \""+trigger+"\" }\nlifecycle {\n create_before_destroy = true\n}") +
			part("stage", "v1", "name = \"v1\"\ndeployment_id = datadack_api_deployment.v1.id\nvariables = { host = \"a\" }\nroute_throttles = { \"GET /pets\" = { rate = 0.5, burst = 1 } }") + more
	}
	limited := part("stage", "default", "name = \"$default\"\ndescription = \"Live\"\nthrottle = {\n rate = 5\n burst = 10\n}")
	pt.Run(t, s,
		resource.TestStep{Config: config("1", limited), Check: pt.All(has(t, s, "apistage", "stageName", "v1", "autoDeploy", false), has(t, s, "apistage", "stageName", "$default", "description", "Live"), has(t, s, "apistage", "stageName", "$default", "autoDeploy", true))},
		imported(name, "api_id", "name"),
		imported(first, "api_id", "name"),
		// The stage moves to the new deployment before the old one goes.
		resource.TestStep{Config: config("2", limited), ConfigPlanChecks: pt.Will(name, plancheck.ResourceActionUpdate), Check: func(*terraform.State) error { pt.Only(t, s, "apideployment"); return nil }},
		// The stage that an API comes with stays, as it came.
		resource.TestStep{Config: config("2", ""), Check: pt.All(has(t, s, "apistage", "stageName", "$default", "description", ""), has(t, s, "apistage", "stageName", "$default", "autoDeploy", true))},
		resource.TestStep{Config: web + part("stage", "v1", `name = "v1"`), Check: pt.All(has(t, s, "apistage", "stageName", "v1", "autoDeploy", true), has(t, s, "apistage", "stageName", "v1", "deploymentId", ""))},
		// Somebody left it with nothing to serve.
		resource.TestStep{PreConfig: func() {
			s.Change("apistage", pt.Only(t, s, "api")+"/v1", datadacktest.Object{"autoDeploy": false})
		}, Config: web + part("stage", "v1", `name = "v1"`), ConfigPlanChecks: pt.Will(name, plancheck.ResourceActionUpdate), Check: has(t, s, "apistage", "stageName", "v1", "autoDeploy", true)},
	)
}

func TestUsagePlan(t *testing.T) {
	s := datadacktest.New(t)
	const name, key = "datadack_api_usage_plan.free", "datadack_api_key.partner"
	config := func(keyFields, fields string) string {
		return api("") + part("stage", "v1", `name = "v1"`) + "resource \"datadack_api_key\" \"partner\" {\n name = \"partner\"\n" + keyFields + "\n}\nresource \"datadack_api_usage_plan\" \"free\" {\n name = \"free\"\n" + fields + "\n}\n"
	}
	full := "description = \"For all\"\napi_key_ids = [datadack_api_key.partner.id]\nstages = [{ api_id = datadack_api.shop.id, stage = datadack_api_stage.v1.name }, { api_id = datadack_api.shop.id, stage = \"$default\" }]\nthrottle = { rate = 1, burst = 2 }\nquota = { limit = 100, period = \"DAY\" }"
	var value string
	pt.Run(t, s,
		resource.TestStep{Config: config("", "throttle = { burst = 2 }"), ExpectError: pt.Matches(`attribute "rate" is required`)},
		// It fails after the plan was made: the plan is not lost.
		resource.TestStep{Config: config("", `api_key_ids = ["nobody"]`), ExpectError: pt.Matches("Invalid API key identifier")},
		resource.TestStep{Config: config("", full), Check: pt.All(pt.Value(name, "stages.#", "2"), func(st *terraform.State) error {
			pt.Only(t, s, "apiplan")
			if value = st.RootModule().Resources[key].Primary.Attributes["value"]; value == "" {
				t.Error("the key has no value")
			}
			return nil
		})},
		imported(name, "id"),
		imported(key, "id"),
		resource.TestStep{Config: config("enabled = false\ndescription = \"Off\"", "api_key_ids = [datadack_api_key.partner.id]"), ConfigPlanChecks: pt.Will(key, plancheck.ResourceActionUpdate),
			Check: pt.All(pt.Value(key, "enabled", "false"), resource.TestCheckNoResourceAttr(name, "quota.limit"), resource.TestCheckNoResourceAttr(name, "stages.#"), func(st *terraform.State) error {
				if st.RootModule().Resources[key].Primary.Attributes["value"] != value {
					t.Error("the key's value changed")
				}
				return nil
			})},
	)
}
