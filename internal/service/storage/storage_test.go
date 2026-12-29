package storage_test

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/DataDack/datadack-go/datadacktest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	pt "github.com/DataDack/terraform-provider-datadack/internal/providertest"
)

const (
	disk = "datadack_disk.data"
	link = "datadack_disk_attachment.data"
	// attach joins the disk to the VM of pt.VM.
	attach = `
resource "datadack_disk_attachment" "data" {
  disk_id = datadack_disk.data.id
  vm_id   = datadack_vm.web.id
}
`
)

func data(size int, fields string) string {
	return fmt.Sprintf(`
resource "datadack_disk" "data" {
  name              = "data"
  size_gb           = %d
  availability_zone = "ap-south-3a"
  %s
}
`, size, fields)
}

func dataDisk(t *testing.T, s *datadacktest.Server) string {
	t.Helper()
	for _, d := range s.All("disk") {
		if d["is_boot"] != true {
			return d["id"].(string)
		}
	}
	t.Fatal("there is no data disk")
	return ""
}

func TestDisk(t *testing.T) {
	s := datadacktest.New(t)
	pt.Run(t, s,
		resource.TestStep{Config: data(10, ""), Check: pt.All(pt.Value(disk, "region", "ap-south-3"), func(*terraform.State) error {
			if got := s.All("disk")[0]["billing_cycle"]; got != "monthly" {
				return fmt.Errorf("billing is %v", got)
			}
			return nil
		})},
		resource.TestStep{ResourceName: disk, ImportState: true, ImportStateVerify: true},
		resource.TestStep{Config: data(20, `description = "Orders"`), ConfigPlanChecks: pt.Will(disk, plancheck.ResourceActionUpdate), Check: pt.Value(disk, "size_gb", "20")},
		resource.TestStep{Config: data(10, ""), ExpectError: pt.Matches("The disk has 20 GB")},
		// Without its line the description stays, and the plan is empty.
		resource.TestStep{Config: data(20, ""), PlanOnly: true},
	)
}

func TestDiskBilling(t *testing.T) {
	s := datadacktest.New(t)
	hourly := func(*terraform.State) error {
		if got := s.All("disk")[0]["billing_cycle"]; got != "hourly" {
			return fmt.Errorf("billing is %v", got)
		}
		return nil
	}
	pt.Run(t, s,
		resource.TestStep{Config: data(10, `billing_cycle = "hourly"`), Check: hourly},
		resource.TestStep{Config: data(10, `billing_cycle = "monthly"`), ExpectError: pt.Matches("The billing cannot be changed here")},
		resource.TestStep{ResourceName: disk, ImportState: true, ImportStateVerify: true},
		resource.TestStep{Config: data(10, ""), ConfigPlanChecks: pt.Will(disk, plancheck.ResourceActionNoop), Check: hourly},
	)
}

func TestGrowAnAttachedDisk(t *testing.T) {
	s := datadacktest.New(t)
	base := pt.VM("") + attach
	pt.Run(t, s,
		resource.TestStep{Config: base + data(10, "")},
		resource.TestStep{ResourceName: link, ImportState: true, ImportStateVerify: true},
		resource.TestStep{Config: base + data(20, ""), ExpectError: pt.Matches("only while the VM web is stopped")},
		resource.TestStep{Config: base + data(20, "allow_stopping_vm = true"), Check: pt.All(pt.Value(disk, "size_gb", "20"), func(*terraform.State) error {
			if got := s.All("vm")[0]["status"]; got != "running" {
				return fmt.Errorf("the VM is %v", got)
			}
			return nil
		})},
	)
}

// DataDack does not delete a VM while a detached disk's data is on its host.
// Terraform deletes the disk at the same time, and the VM has to wait for it.
func TestDestroyWaitsForTheDisk(t *testing.T) {
	s := datadacktest.New(t)
	pt.Run(t, s, resource.TestStep{Config: pt.VM("") + attach + data(10, "")})
}

func TestReplacingAVMWithADisk(t *testing.T) {
	s := datadacktest.New(t)
	before := "lifecycle {\n create_before_destroy = true\n}"
	newer := func(fields string) string {
		return pt.VMWith(datadacktest.MachineSmall, datadacktest.ImageUbuntu2604, fields) + attach + data(10, "")
	}
	pt.Run(t, s,
		resource.TestStep{Config: pt.VM(before) + attach + data(10, "")},
		resource.TestStep{Config: newer(before), Check: resource.TestCheckResourceAttrPair(link, "vm_id", "datadack_vm.web", "id")},
	)
}

func TestReplacingAVMWithADiskNeedsTheRightOrder(t *testing.T) {
	s := datadacktest.New(t)
	config := pt.VM("") + attach + data(10, "")
	pt.Run(t, s,
		resource.TestStep{Config: config},
		resource.TestStep{Config: pt.VMWith(datadacktest.MachineSmall, datadacktest.ImageUbuntu2604, "") + attach + data(10, ""), ExpectError: pt.Matches("create_before_destroy = true")},
	)
}

func TestAttachmentChangedInTheConsole(t *testing.T) {
	s := datadacktest.New(t)
	config := pt.VM("") + attach + data(10, "")
	pt.Run(t, s,
		resource.TestStep{Config: config},
		resource.TestStep{Config: config, ConfigPlanChecks: pt.Will(link, plancheck.ResourceActionCreate), PreConfig: func() {
			s.Change("disk", dataDisk(t, s), datadacktest.Object{"instance_id": nil, "status": "available"})
		}},
	)
}

// The answer to an attach is lost. It worked, and is not sent again.
func TestLostAnswerToAnAttach(t *testing.T) {
	s := datadacktest.New(t)
	base := pt.VM("") + data(10, "")
	pt.Run(t, s,
		resource.TestStep{Config: base},
		resource.TestStep{Config: base + attach, PreConfig: func() {
			s.Inject(datadacktest.Fault{Method: http.MethodPost, Path: "/api/v1/compute/diskstorage/" + dataDisk(t, s) + "/attach", Lose: true})
			s.Requests()
		}, Check: func(*terraform.State) error {
			if n := pt.Sent(s, "/attach"); n != 1 {
				return fmt.Errorf("attach was sent %d times", n)
			}
			return nil
		}},
	)
}

func TestSeveralDisksOnOneVM(t *testing.T) {
	s := datadacktest.New(t)
	pt.Run(t, s, resource.TestStep{Config: pt.VM("") + `
resource "datadack_disk" "many" {
  count             = 4
  name              = "data-${count.index}"
  size_gb           = 10
  availability_zone = "ap-south-3a"
}
resource "datadack_disk_attachment" "many" {
  count   = 4
  disk_id = datadack_disk.many[count.index].id
  vm_id   = datadack_vm.web.id
}
resource "datadack_static_ip" "web" {
  name   = "web"
  region = "ap-south-3"
}
resource "datadack_static_ip_attachment" "web" {
  static_ip_id = datadack_static_ip.web.id
  vm_id        = datadack_vm.web.id
}
`})
}
