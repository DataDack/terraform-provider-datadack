package vpc_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/DataDack/datadack-go/datadacktest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	pt "github.com/DataDack/terraform-provider-datadack/internal/providertest"
)

const (
	address = `
resource "datadack_static_ip" "web" {
  name   = "web"
  region = "ap-south-3"
}
`
	give = `
resource "datadack_static_ip_attachment" "web" {
  static_ip_id = datadack_static_ip.web.id
  vm_id        = datadack_vm.web.id
}
`
)

func TestStaticIP(t *testing.T) {
	s := datadacktest.New(t)
	running := func(*terraform.State) error {
		if got := s.All("vm")[0]["status"]; got != "running" {
			return fmt.Errorf("the VM is %v", got)
		}
		return nil
	}
	pt.Run(t, s,
		resource.TestStep{Config: address, Check: resource.TestCheckResourceAttrSet("datadack_static_ip.web", "ip_address")},
		resource.TestStep{ResourceName: "datadack_static_ip.web", ImportState: true, ImportStateVerify: true},
		resource.TestStep{Config: address + pt.VM("") + give, Check: pt.All(running,
			resource.TestCheckResourceAttrPair("datadack_static_ip_attachment.web", "ip_address", "datadack_static_ip.web", "ip_address"))},
		resource.TestStep{ResourceName: "datadack_static_ip_attachment.web", ImportState: true, ImportStateVerify: true},
		// The VM's own public_ip_type stays none, and nothing is left to change.
		resource.TestStep{Config: address + pt.VM("") + give, Check: pt.All(pt.Value("datadack_vm.web", "public_ip_type", "none"),
			resource.TestCheckResourceAttrPair("datadack_vm.web", "public_ip", "datadack_static_ip.web", "ip_address"))},
		// Another machine type keeps the address.
		resource.TestStep{Config: address + pt.VMWith(datadacktest.MachineLarge, datadacktest.ImageUbuntu2404, "allow_stopping_vm = true") + give,
			ConfigPlanChecks: pt.Will("datadack_vm.web", plancheck.ResourceActionUpdate), Check: running},
		resource.TestStep{Config: address + pt.VMWith(datadacktest.MachineLarge, datadacktest.ImageUbuntu2404, ""), Check: running},
	)
}

func TestStaticIPBilling(t *testing.T) {
	s := datadacktest.New(t)
	with := func(line string) string { return strings.Replace(address, "{\n", "{\n"+line+"\n", 1) }
	hourly := func(*terraform.State) error {
		if got := s.All("ip")[0]["billing_cycle"]; got != "hourly" {
			return fmt.Errorf("billing is %v", got)
		}
		return nil
	}
	pt.Run(t, s,
		resource.TestStep{Config: with(`billing_cycle = "hourly"`), Check: hourly},
		resource.TestStep{Config: with(`billing_cycle = "monthly"`), ExpectError: pt.Matches("The billing cannot be changed here")},
		resource.TestStep{ResourceName: "datadack_static_ip.web", ImportState: true, ImportStateVerify: true},
		resource.TestStep{Config: address, ConfigPlanChecks: pt.Will("datadack_static_ip.web", plancheck.ResourceActionNoop), Check: hourly},
	)
}

func TestStaticIPInUseElsewhere(t *testing.T) {
	s := datadacktest.New(t)
	use := func(kind string, id any) func() {
		return func() {
			s.Change("ip", pt.Only(t, s, "ip"), datadacktest.Object{"association_type": kind, "association_id": id})
		}
	}
	pt.Run(t, s,
		resource.TestStep{Config: address},
		resource.TestStep{Config: address + pt.VM("") + give, PreConfig: use("load_balancer", "lb-1"), ExpectError: pt.Matches("attached to a load_balancer")},
		resource.TestStep{Config: address, Destroy: true, ExpectError: pt.Matches("Detach it there first")},
		resource.TestStep{Config: address, PreConfig: use("", nil)},
	)
}
