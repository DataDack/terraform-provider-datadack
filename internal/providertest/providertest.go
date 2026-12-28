// Package providertest runs the provider with a real Terraform against a fake
// DataDack.
package providertest

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/DataDack/datadack-go/datadacktest"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/DataDack/terraform-provider-datadack/internal/provider"
)

// VPC is a configuration that other resources' tests build on.
const VPC = `
resource "datadack_vpc" "main" {
  name   = "shop"
  cidr   = "10.0.0.0/16"
  region = "ap-south-3"
}
`

// Rule is a VPC with a security group and one rule that has these fields.
func Rule(fields string) string {
	return VPC + `
resource "datadack_security_group" "web" {
  name   = "web"
  vpc_id = datadack_vpc.main.id
}
resource "datadack_security_group_rule" "one" {
  security_group_id = datadack_security_group.web.id
  ` + fields + "\n}\n"
}

// Run applies the steps, then destroys everything and checks that nothing is
// left. Tests run at the same time, so each needs its own fake.
func Run(t *testing.T, s *datadacktest.Server, steps ...resource.TestStep) {
	t.Helper()
	RunWithKey(t, s, datadacktest.AccessKey, steps...)
}

// RunWithKey is Run with another access key in the environment.
func RunWithKey(t *testing.T, s *datadacktest.Server, key string, steps ...resource.TestStep) {
	t.Helper()
	p := provider.NewForTests(map[string]string{"DATADACK_ACCESS_KEY": key, "DATADACK_ENDPOINT": s.URL})
	resource.ParallelTest(t, resource.TestCase{
		IsUnitTest:               true,
		ProtoV6ProviderFactories: map[string]func() (tfprotov6.ProviderServer, error){"datadack": providerserver.NewProtocol6WithError(p)},
		Steps:                    steps,
		CheckDestroy: func(*terraform.State) error {
			for _, kind := range []string{"vpc", "subnet", "group", "rule"} {
				if left := s.All(kind); len(left) > 0 {
					return fmt.Errorf("left behind: %s %v", kind, left)
				}
			}
			return nil
		},
	})
}

// Value checks a field of the state.
func Value(name, field, want string) resource.TestCheckFunc {
	return resource.TestCheckResourceAttr(name, field, want)
}

// All joins checks.
func All(checks ...resource.TestCheckFunc) resource.TestCheckFunc {
	return resource.ComposeAggregateTestCheckFunc(checks...)
}

// Will checks what the plan does to a resource.
func Will(name string, action plancheck.ResourceActionType) resource.ConfigPlanChecks {
	return resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(name, action)}}
}

// Matches finds a text in an error. Terraform wraps long lines, so any space
// may be a line break.
func Matches(text string) *regexp.Regexp {
	return regexp.MustCompile(strings.ReplaceAll(regexp.QuoteMeta(text), " ", `[\s│]+`))
}
