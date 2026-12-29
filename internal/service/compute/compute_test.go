package compute_test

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

const vm = "datadack_vm.web"

func imports(name string, ignore ...string) resource.TestStep {
	return resource.TestStep{ResourceName: name, ImportState: true, ImportStateVerify: true, ImportStateVerifyIgnore: ignore}
}

func key(name, public string) string {
	return fmt.Sprintf("resource \"datadack_ssh_key\" \"me\" {\n name = %q\n public_key = %q\n}\n", name, public)
}

func TestSSHKey(t *testing.T) {
	s := datadacktest.New(t)
	pt.Run(t, s,
		resource.TestStep{Config: key("me", "not a key"), ExpectError: pt.Matches("must be a public key")},
		resource.TestStep{Config: key("me", "ssh-ed25519 AAAA me"), Check: resource.TestCheckResourceAttrSet("datadack_ssh_key.me", "fingerprint")},
		imports("datadack_ssh_key.me"),
		// A new name deletes the key and saves the same one again.
		resource.TestStep{Config: key("you", "ssh-ed25519 AAAA me"), ConfigPlanChecks: pt.Will("datadack_ssh_key.me", plancheck.ResourceActionReplace),
			Check: pt.Value("datadack_ssh_key.me", "name", "you")},
		resource.TestStep{Config: key("you", "ssh-ed25519 BBBB me"), ConfigPlanChecks: pt.Will("datadack_ssh_key.me", plancheck.ResourceActionReplace)},
	)
}

func TestSSHKeyThatExists(t *testing.T) {
	s := datadacktest.New(t)
	config := key("me", "ssh-ed25519 AAAA me")
	pt.Run(t, s,
		resource.TestStep{Config: config},
		resource.TestStep{Config: config + strings.Replace(key("copy", "ssh-ed25519 AAAA other"), `"me"`, `"copy"`, 1), ExpectError: pt.Matches(`already saved in the account as "me"`)},
	)
}

func TestVMInAVPC(t *testing.T) {
	s := datadacktest.New(t)
	config := func(groups, fields string) string {
		return pt.VPC + `
resource "datadack_subnet" "app" {
  vpc_id            = datadack_vpc.main.id
  cidr              = "10.0.1.0/24"
  availability_zone = "ap-south-3b"
}
resource "datadack_security_group" "a" {
  name   = "group-a"
  vpc_id = datadack_vpc.main.id
}
resource "datadack_security_group" "b" {
  name   = "group-b"
  vpc_id = datadack_vpc.main.id
}
resource "datadack_vm" "web" {
  name         = "web"
  machine_type = "dd.compute.8"
  image_id     = "` + datadacktest.ImageUbuntu2404 + `"
  subnet_id    = datadack_subnet.app.id
  ` + groups + "\n" + fields + "\n}\n"
	}
	a, b := `security_group_ids = [datadack_security_group.a.id]`, `security_group_ids = [datadack_security_group.b.id]`
	pt.Run(t, s,
		// The zone comes from the subnet, the group from the VPC.
		resource.TestStep{Config: config("", ""), Check: pt.All(
			pt.Value(vm, "availability_zone", "ap-south-3b"), pt.Value(vm, "region", "ap-south-3"), pt.Value(vm, "security_group_ids.#", "1"),
			pt.Value(vm, "boot_disk_gb", "30"), pt.Value(vm, "public_ip", ""), resource.TestCheckResourceAttrSet(vm, "private_ip"),
			resource.TestCheckResourceAttrPair(vm, "vpc_id", "datadack_vpc.main", "id"))},
		imports(vm),
		resource.TestStep{Config: config(a, ""), ConfigPlanChecks: pt.Will(vm, plancheck.ResourceActionUpdate),
			Check: resource.TestCheckTypeSetElemAttrPair(vm, "security_group_ids.*", "datadack_security_group.a", "id")},
		resource.TestStep{Config: config(b, ""), Check: pt.All(pt.Value(vm, "security_group_ids.#", "1"),
			resource.TestCheckTypeSetElemAttrPair(vm, "security_group_ids.*", "datadack_security_group.b", "id"))},
		resource.TestStep{Config: config(b, `private_ip = "10.0.1.77"`), ConfigPlanChecks: pt.Will(vm, plancheck.ResourceActionReplace),
			Check: pt.Value(vm, "private_ip", "10.0.1.77")},
	)
}

func TestVMUpdatesWithoutAStop(t *testing.T) {
	s := datadacktest.New(t)
	pt.Run(t, s,
		resource.TestStep{Config: pt.VM(`public_ip_type = "dynamic"`), Check: resource.TestCheckResourceAttrSet(vm, "public_ip")},
		resource.TestStep{
			PreConfig: func() { s.Requests() },
			Config: strings.Replace(pt.VM(`public_ip_type = "static"
				description = "Front"
				termination_protection = true`), `"web"
  machine`, `"front"
  machine`, 1),
			ConfigPlanChecks: pt.Will(vm, plancheck.ResourceActionUpdate),
			Check: pt.All(pt.Value(vm, "name", "front"), pt.Value(vm, "description", "Front"), pt.Value(vm, "public_ip_type", "static"), func(*terraform.State) error {
				if n := pt.Sent(s, "/actions/"); n != 0 {
					return fmt.Errorf("the VM was stopped or started")
				}
				return nil
			}),
		},
		resource.TestStep{Config: pt.VM(`public_ip_type = "static"`), Destroy: true, ExpectError: pt.Matches("termination protection is enabled")},
		resource.TestStep{Config: pt.VM(`public_ip_type = "static"`), Check: pt.Value(vm, "termination_protection", "false")},
	)
}

func TestMonthlyVMStaysUntilItsMonthEnds(t *testing.T) {
	s := datadacktest.New(t)
	refused := func(destroy bool, config string) resource.TestStep {
		return resource.TestStep{Config: config, Destroy: destroy, ExpectError: pt.Matches("stays until its billing month ends on 31 January 2027")}
	}
	pt.Run(t, s,
		resource.TestStep{Config: pt.VM(""), Check: func(*terraform.State) error { s.HoldMonthlyVMs(true); return nil }},
		refused(true, pt.VM("")),
		// The VM is still there and still in the state.
		resource.TestStep{Config: pt.VM(""), ConfigPlanChecks: pt.Will(vm, plancheck.ResourceActionNoop)},
		// On hourly billing it can go: the test destroys it at its end.
		resource.TestStep{Config: pt.VM(`billing_cycle = "hourly"`)},
	)
}

func TestVMBilling(t *testing.T) {
	s := datadacktest.New(t)
	billing := func(want string, sent int) resource.TestCheckFunc {
		return func(*terraform.State) error {
			if got := s.All("vm")[0]["billing_cycle"]; got != want {
				return fmt.Errorf("billing is %v, want %s", got, want)
			}
			if n := pt.Sent(s, "/billing-cycle"); n != sent {
				return fmt.Errorf("the billing was sent %d times, want %d", n, sent)
			}
			return nil
		}
	}
	update := pt.Will(vm, plancheck.ResourceActionUpdate)
	pt.Run(t, s,
		resource.TestStep{Config: pt.VM(`billing_cycle = "yearly"`), ExpectError: pt.Matches("value must be one of")},
		resource.TestStep{Config: pt.VM(`billing_cycle = "hourly"`), Check: billing("hourly", 0)},
		imports(vm),
		resource.TestStep{Config: pt.VM(`billing_cycle = "monthly"`), ConfigPlanChecks: update, Check: billing("monthly", 1)},
		resource.TestStep{Config: pt.VM(`billing_cycle = "hourly"`), ConfigPlanChecks: update, Check: billing("hourly", 1)},
		// Leaving it out never charges a month.
		resource.TestStep{Config: pt.VM(""), ConfigPlanChecks: pt.Will(vm, plancheck.ResourceActionNoop), Check: pt.All(billing("hourly", 0), pt.Value(vm, "billing_cycle", "hourly"))},
		// Somebody changed it in the console.
		resource.TestStep{PreConfig: func() { s.Change("vm", pt.Only(t, s, "vm"), datadacktest.Object{"billing_cycle": "monthly"}) },
			Config: pt.VM(`billing_cycle = "hourly"`), ConfigPlanChecks: update, Check: billing("hourly", 1)},
	)
}

func TestVMUpdatesThatNeedAStop(t *testing.T) {
	s := datadacktest.New(t)
	large := func(fields string) string {
		return pt.VMWith(datadacktest.MachineLarge, datadacktest.ImageUbuntu2404, fields)
	}
	status := func(want string) resource.TestCheckFunc {
		return func(*terraform.State) error {
			if got := s.All("vm")[0]["status"]; got != want {
				return fmt.Errorf("the VM is %v, want %s", got, want)
			}
			return nil
		}
	}
	pt.Run(t, s,
		resource.TestStep{Config: pt.VM("")},
		// Refused by the plan, before anything changed.
		resource.TestStep{Config: large(""), ExpectError: pt.Matches("only while the VM web is stopped")},
		resource.TestStep{Config: pt.VM("boot_disk_gb = 50"), ExpectError: pt.Matches("only while the VM web is stopped")},
		resource.TestStep{Config: pt.VM(`public_ip_type = "static"`), ExpectError: pt.Matches("only while the VM web is stopped")},
		resource.TestStep{Config: pt.VM("boot_disk_gb = 20\nallow_stopping_vm = true"), ExpectError: pt.Matches("The boot disk has 30 GB")},
		resource.TestStep{Config: large("boot_disk_gb = 50\npublic_ip_type = \"static\"\nallow_stopping_vm = true"), ConfigPlanChecks: pt.Will(vm, plancheck.ResourceActionUpdate),
			Check: pt.All(pt.Value(vm, "machine_type", datadacktest.MachineLarge), pt.Value(vm, "boot_disk_gb", "50"), resource.TestCheckResourceAttrSet(vm, "public_ip"), status("running"))},
		// A VM that somebody stopped needs no permission, and stays stopped.
		resource.TestStep{PreConfig: func() { s.Change("vm", pt.Only(t, s, "vm"), datadacktest.Object{"status": "stopped"}) },
			Config: pt.VM("boot_disk_gb = 50\npublic_ip_type = \"static\""), Check: pt.All(pt.Value(vm, "machine_type", datadacktest.MachineSmall), status("stopped"))},
	)
}

// The change fails while the VM is stopped for it. The VM must run again.
func TestVMIsStartedAgainAfterAFailure(t *testing.T) {
	s := datadacktest.New(t)
	config := pt.VMWith(datadacktest.MachineLarge, datadacktest.ImageUbuntu2404, "allow_stopping_vm = true")
	pt.Run(t, s,
		resource.TestStep{Config: pt.VM("")},
		resource.TestStep{Config: config, ExpectError: pt.Matches("no host has room"), PreConfig: func() {
			s.Inject(datadacktest.Fault{Method: "POST", Path: "/api/v1/compute/instances/" + pt.Only(t, s, "vm") + "/machine-type", Status: 409, Message: "no host has room"})
		}},
		resource.TestStep{Config: config, Check: pt.Value(vm, "machine_type", datadacktest.MachineLarge), PreConfig: func() {
			if got := s.All("vm")[0]["status"]; got != "running" {
				t.Errorf("the VM is %v", got)
			}
		}},
	)
}

// A new VM takes the old one's place, so nothing has to stop, and the new disk
// may be smaller.
func TestReplacingAVMNeedsNoStop(t *testing.T) {
	s := datadacktest.New(t)
	pt.Run(t, s,
		resource.TestStep{Config: pt.VM("boot_disk_gb = 50")},
		resource.TestStep{Config: pt.VMWith(datadacktest.MachineLarge, datadacktest.ImageUbuntu2604, "boot_disk_gb = 40"),
			ConfigPlanChecks: pt.Will(vm, plancheck.ResourceActionReplace), Check: pt.Value(vm, "boot_disk_gb", "40")},
	)
}

func TestVMThatFailsToLaunch(t *testing.T) {
	s := datadacktest.New(t)
	s.FailProvisioning("no address is left")
	pt.Run(t, s,
		resource.TestStep{Config: pt.VM(""), ExpectError: pt.Matches("no address is left")},
		// Terraform knows the broken VM and replaces it.
		resource.TestStep{Config: pt.VM(""), PreConfig: func() { s.FailProvisioning("") }, ConfigPlanChecks: pt.Will(vm, plancheck.ResourceActionReplace),
			Check: func(*terraform.State) error {
				if n := len(s.All("vm")); n != 1 {
					return fmt.Errorf("%d VMs", n)
				}
				return nil
			}},
	)
}

func TestVMMistakes(t *testing.T) {
	s := datadacktest.New(t)
	var steps []resource.TestStep
	for config, want := range map[string]string{
		pt.VMWith("dd.huge", datadacktest.ImageUbuntu2404, ""):                 "there are: dd.compute.16, dd.compute.8",
		pt.VM("boot_disk_gb = 5"):                                              "must be at least 10",
		pt.VM(`public_ip_type = "reserved"`):                                   "value must be one of",
		pt.VM(`private_ip = "10.0.0.5"`):                                       `"subnet_id" must be specified`,
		pt.VM("security_group_ids = []"):                                       "at least 1 element",
		strings.Replace(pt.VM(""), `availability_zone = "ap-south-3a"`, "", 1): "At least one of these attributes must be configured",
		`data "datadack_image" "x" {
			os = "ubuntu"
			version = "1.0"
		}`: "It has: ubuntu 26.04",
	} {
		steps = append(steps, resource.TestStep{Config: config, ExpectError: pt.Matches(want), PlanOnly: true})
	}
	pt.Run(t, s, steps...)
}

func TestVMWithSnapshotsIsNotDestroyed(t *testing.T) {
	s := datadacktest.New(t)
	pt.Run(t, s,
		resource.TestStep{Config: pt.VM("")},
		resource.TestStep{Config: pt.VM(""), Destroy: true, ExpectError: pt.Matches("snapshot before-upgrade"), PreConfig: func() {
			s.Put("snapshot", datadacktest.Object{"id": "snap", "name": "before-upgrade", "kind": "manual", "instance_id": pt.Only(t, s, "vm")})
		}},
		resource.TestStep{Config: pt.VM(""), PreConfig: func() { s.Drop("snapshot", "snap") }},
	)
}

// An older VM carries an id that the machine type had before.
func TestVMWithAFormerMachineTypeID(t *testing.T) {
	s := datadacktest.New(t)
	config := pt.VMWith(datadacktest.MachineLarge, datadacktest.ImageUbuntu2404, "")
	pt.Run(t, s, resource.TestStep{Config: config}, resource.TestStep{Config: config, PlanOnly: true, PreConfig: func() {
		s.Change("vm", pt.Only(t, s, "vm"), datadacktest.Object{"machine_type_id": datadacktest.MachineLargeFormerID})
	}})
}
