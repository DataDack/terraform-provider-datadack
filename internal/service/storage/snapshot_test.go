package storage_test

import (
	"testing"

	"github.com/DataDack/datadack-go/datadacktest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"

	pt "github.com/DataDack/terraform-provider-datadack/internal/providertest"
)

func snapshot(name, fields string) string {
	return "resource \"datadack_vm_snapshot\" \"" + name + "\" {\n  name  = \"" + name + "\"\n  vm_id = datadack_vm.web.id\n  " + fields + "\n}\n"
}

func TestVMSnapshot(t *testing.T) {
	const name = "datadack_vm_snapshot.before"
	s := datadacktest.New(t)
	both := snapshot("before", `description = "Before the upgrade"`) + snapshot("other", "")
	pt.Run(t, s,
		// Two of one VM at once: they wait for each other.
		resource.TestStep{Config: pt.VM("") + both, Check: pt.All(resource.TestCheckResourceAttrSet(name, "size_gb"), pt.Value(name, "description", "Before the upgrade"))},
		resource.TestStep{ResourceName: name, ImportState: true, ImportStateVerify: true},
		resource.TestStep{Config: pt.VM("") + snapshot("before", ""), ConfigPlanChecks: pt.Will(name, plancheck.ResourceActionUpdate), Check: resource.TestCheckNoResourceAttr(name, "description")},
		resource.TestStep{PreConfig: func() { s.FailProvisioning("could not be taken on the host") }, Config: pt.VM("") + both, ExpectError: pt.Matches("could not be taken on the host")},
		resource.TestStep{PreConfig: func() { s.FailProvisioning("") }, Config: pt.VM("") + both, ConfigPlanChecks: pt.Will("datadack_vm_snapshot.other", plancheck.ResourceActionDestroyBeforeCreate)},
	)
}

func schedule(fields string) string {
	return "resource \"datadack_snapshot_schedule\" \"nightly\" {\n  name = \"nightly\"\n  " + fields + "\n}\n"
}

func TestSnapshotSchedule(t *testing.T) {
	const name = "datadack_snapshot_schedule.nightly"
	pt.Run(t, datadacktest.New(t),
		resource.TestStep{Config: schedule("frequency = \"daily\"\ntime_of_day = \"03:30\"\nkeep_count = 7"), Check: pt.All(pt.Value(name, "time_zone", "Asia/Kolkata"), pt.Value(name, "enabled", "true"))},
		resource.TestStep{ResourceName: name, ImportState: true, ImportStateVerify: true},
		resource.TestStep{Config: schedule("frequency = \"weekly\"\ntime_of_day = \"03:30\"\ndays_of_week = [\"sun\", \"wed\"]\nkeep_days = 30\ntime_zone = \"UTC\"\ndescription = \"x\""),
			ConfigPlanChecks: pt.Will(name, plancheck.ResourceActionUpdate), Check: pt.All(pt.Value(name, "days_of_week.#", "2"), resource.TestCheckNoResourceAttr(name, "keep_count"))},
		resource.TestStep{Config: schedule("frequency = \"hourly\"\ninterval_hours = 6\nkeep_count = 4\nenabled = false"),
			Check: pt.All(pt.Value(name, "enabled", "false"), resource.TestCheckNoResourceAttr(name, "time_of_day"), resource.TestCheckNoResourceAttr(name, "description"))},
		resource.TestStep{Config: schedule("frequency = \"hourly\"\ninterval_hours = 6\nkeep_count = 4"), Check: pt.Value(name, "enabled", "true")},
	)
}

func TestSnapshotScheduleThatStartsOff(t *testing.T) {
	const name = "datadack_snapshot_schedule.nightly"
	pt.Run(t, datadacktest.New(t), resource.TestStep{Config: schedule("frequency = \"hourly\"\ninterval_hours = 1\nkeep_count = 1\nenabled = false"), Check: pt.Value(name, "enabled", "false")})
}

func TestScheduleMistakes(t *testing.T) {
	for want, fields := range map[string]string{
		"daily needs time_of_day":        "frequency = \"daily\"\nkeep_count = 1",
		"daily has no interval_hours":    "frequency = \"daily\"\ntime_of_day = \"03:30\"\ninterval_hours = 2\nkeep_count = 1",
		"weekly needs days_of_week":      "frequency = \"weekly\"\ntime_of_day = \"03:30\"\nkeep_count = 1",
		"hourly needs interval_hours":    "frequency = \"hourly\"\nkeep_count = 1",
		"At least one attribute out of":  "frequency = \"hourly\"\ninterval_hours = 1",
		"must be a time from 00:00":      "frequency = \"daily\"\ntime_of_day = \"24:00\"\nkeep_count = 1",
		"value must be between 1 and 10": "frequency = \"hourly\"\ninterval_hours = 1\nkeep_count = 11",
	} {
		t.Run(want, func(t *testing.T) {
			pt.Run(t, datadacktest.New(t), resource.TestStep{Config: schedule(fields), PlanOnly: true, ExpectError: pt.Matches(want)})
		})
	}
}

func attached(fields string) string {
	return pt.VM("") + schedule("frequency = \"hourly\"\ninterval_hours = 6\nkeep_count = 4") + `
resource "datadack_snapshot_schedule_attachment" "web" {
  snapshot_schedule_id = datadack_snapshot_schedule.nightly.id
  vm_id                = datadack_vm.web.id
  ` + fields + "\n}\n"
}

func TestSnapshotScheduleAttachment(t *testing.T) {
	const name = "datadack_snapshot_schedule_attachment.web"
	s := datadacktest.New(t)
	take := func() {
		vm, schedule := pt.Only(t, s, "vm"), pt.Only(t, s, "snapschedule")
		for _, n := range []string{"auto-1", "auto-2"} {
			s.Put("snapshot", datadacktest.Object{"id": n, "name": n, "instance_id": vm, "schedule_id": schedule, "kind": "scheduled", "status": "available"})
		}
	}
	pt.Run(t, s,
		resource.TestStep{Config: attached("")},
		resource.TestStep{ResourceName: name, ImportState: true, ImportStateVerify: true},
		// The VM stays while the schedule's snapshots would be lost with it.
		resource.TestStep{PreConfig: take, Config: attached(""), Destroy: true, ExpectError: pt.Matches("snapshot auto-1")},
		resource.TestStep{PreConfig: func() { s.Drop("snapshot", "auto-1"); s.Drop("snapshot", "auto-2") }, Config: attached("delete_snapshots = true")},
		resource.TestStep{PreConfig: take, Config: attached("delete_snapshots = true"), Destroy: true},
	)
}
