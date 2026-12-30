package vpc_test

import (
	"testing"

	"github.com/DataDack/datadack-go/datadacktest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"

	pt "github.com/DataDack/terraform-provider-datadack/internal/providertest"
)

func extra(fields, more string) string {
	return pt.VPC + `
resource "datadack_subnet" "app" {
  name              = "app"
  vpc_id            = datadack_vpc.main.id
  cidr              = "10.0.1.0/24"
  availability_zone = "ap-south-3a"
}
resource "datadack_security_group" "web" {
  name   = "web"
  vpc_id = datadack_vpc.main.id
}
resource "datadack_network_interface" "extra" {
  subnet_id = datadack_subnet.app.id
  ` + fields + "\n}\n" + more
}

func vmIn(name string) string {
	return `
resource "datadack_vm" "` + name + `" {
  name         = "` + name + `"
  machine_type = "` + datadacktest.MachineSmall + `"
  image_id     = "` + datadacktest.ImageUbuntu2404 + `"
  subnet_id    = datadack_subnet.app.id
}
`
}

func plugged(vm string) string {
	return vmIn("one") + vmIn("two") + `
resource "datadack_network_interface_attachment" "extra" {
  network_interface_id = datadack_network_interface.extra.id
  vm_id                = datadack_vm.` + vm + `.id
}
`
}

func TestNetworkInterface(t *testing.T) {
	s := datadacktest.New(t)
	const name, attachment = "datadack_network_interface.extra", "datadack_network_interface_attachment.extra"
	pt.Run(t, s,
		resource.TestStep{Config: extra("", ""), Check: pt.All(resource.TestCheckResourceAttrSet(name, "private_ip"), resource.TestCheckResourceAttrSet(name, "name"),
			resource.TestCheckNoResourceAttr(name, "description"), resource.TestCheckNoResourceAttr(name, "security_group_ids.#"))},
		resource.TestStep{Config: extra("name = \"backup\"\ndescription = \"For backups\"", ""), ConfigPlanChecks: pt.Will(name, plancheck.ResourceActionUpdate),
			Check: pt.All(pt.Value(name, "name", "backup"), pt.Value(name, "description", "For backups"))},
		resource.TestStep{Config: extra("private_ip = \"10.0.1.50\"\nsecurity_group_ids = [datadack_security_group.web.id]", plugged("one")),
			ConfigPlanChecks: pt.Will(name, plancheck.ResourceActionDestroyBeforeCreate), Check: pt.All(pt.Value(name, "private_ip", "10.0.1.50"), pt.Value(name, "security_group_ids.#", "1"))},
		resource.TestStep{ResourceName: name, ImportState: true, ImportStateVerify: true},
		resource.TestStep{ResourceName: attachment, ImportState: true, ImportStateVerify: true},
		resource.TestStep{Config: extra("private_ip = \"10.0.1.50\"\nsecurity_group_ids = [datadack_security_group.web.id]", plugged("two")),
			ConfigPlanChecks: pt.Will(attachment, plancheck.ResourceActionDestroyBeforeCreate), Check: resource.TestCheckResourceAttrPair(attachment, "vm_id", "datadack_vm.two", "id")},
	)
}

func TestAttachedNetworkInterfaceIsNotDeleted(t *testing.T) {
	s := datadacktest.New(t)
	without := pt.VPC
	pt.Run(t, s,
		resource.TestStep{Config: extra("", "")},
		resource.TestStep{Config: without, ExpectError: pt.Matches("Terraform did not attach it there"), PreConfig: func() {
			s.Change("eni", pt.Only(t, s, "eni"), datadacktest.Object{"instance_id": "0b000000-0000-7000-8000-00000000ffff"})
		}},
		resource.TestStep{Config: without, PreConfig: func() { s.Change("eni", pt.Only(t, s, "eni"), datadacktest.Object{"instance_id": nil}) }},
	)
}

func TestNetworkInterfaceAddress(t *testing.T) {
	pt.Run(t, datadacktest.New(t), resource.TestStep{Config: extra(`private_ip = "10.0.1.50/32"`, ""), PlanOnly: true, ExpectError: pt.Matches("Not an IPv4 address")})
}
