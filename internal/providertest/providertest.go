// Package providertest runs the provider with a real Terraform against a fake
// DataDack.
package providertest

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"math/big"
	"regexp"
	"strings"
	"testing"
	"time"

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

// VM is a small VM outside a VPC that also has these fields.
func VM(fields string) string {
	return VMWith(datadacktest.MachineSmall, datadacktest.ImageUbuntu2404, fields)
}

// VMWith is VM with another machine type and image.
func VMWith(machineType, image, fields string) string {
	return fmt.Sprintf(`
resource "datadack_vm" "web" {
  name              = "web"
  machine_type      = %q
  image_id          = %q
  availability_zone = "ap-south-3a"
  %s
}
`, machineType, image, fields)
}

// Certificate makes a certificate of a hostname and its key, both in PEM. Two of
// them are never the same.
func Certificate(t *testing.T, hostname string) (certificate, key string) {
	t.Helper()
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	form := &x509.Certificate{SerialNumber: big.NewInt(1), DNSNames: []string{hostname}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(24 * time.Hour)}
	raw, err := x509.CreateCertificate(rand.Reader, form, form, &k.PublicKey, k)
	if err != nil {
		t.Fatal(err)
	}
	secret, err := x509.MarshalPKCS8PrivateKey(k)
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: raw})), string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: secret}))
}

// Only returns the id of the one resource of a kind.
func Only(t *testing.T, s *datadacktest.Server, kind string) string {
	t.Helper()
	rows := s.All(kind)
	if len(rows) != 1 {
		t.Fatalf("%d of %s, want 1: %v", len(rows), kind, rows)
	}
	return rows[0]["id"].(string)
}

// Sent counts the requests since the last look whose method and path hold a
// text.
func Sent(s *datadacktest.Server, text string) int {
	return strings.Count(strings.Join(s.Requests(), "\n"), text)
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
			for _, kind := range []string{"vpc", "subnet", "group", "rule", "vm", "key", "ip", "disk", "snapshot",
				"template", "asg", "policy", "schedule", "refresh", "lb", "listener", "lbrule", "tg", "target",
				"acl", "aclrule", "aclsubnet", "ipset", "ipentry", "eni", "peering",
				"table", "route", "routesubnet", "nat", "vpngateway", "vpnuser", "customergateway", "vpnconnection",
				"snapshot", "snapschedule", "vmschedule", "domain",
				"iampolicy", "role", "iamgroup", "groupuser", "userrole", "attachment", "accesskey", "alarm", "channel",
				"function", "functionurl", "functionschedule",
				"api", "apiintegration", "apiroute", "apiauthorizer", "apistage", "apideployment", "apikey", "apiplan", "app", "apphostname", "certificate"} {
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
