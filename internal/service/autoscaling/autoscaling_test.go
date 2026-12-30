package autoscaling_test

import (
	"fmt"
	"strings"
	"testing"

	datadack "github.com/DataDack/datadack-go"
	"github.com/DataDack/datadack-go/datadacktest"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	pt "github.com/DataDack/terraform-provider-datadack/internal/providertest"
	"github.com/DataDack/terraform-provider-datadack/internal/service/autoscaling"
)

const (
	template = "datadack_launch_template.web"
	group    = "datadack_autoscaling_group.web"
	policy   = "datadack_autoscaling_policy.cpu"
	schedule = "datadack_autoscaling_schedule.morning"
)

func templateWith(fields string) string {
	return fmt.Sprintf(`
resource "datadack_launch_template" "web" {
  name     = "web"
  region   = "ap-south-3"
  image_id = %q
  %s
}
`, datadacktest.ImageUbuntu2404, fields)
}

var small = fmt.Sprintf("machine_type = %q\n", datadacktest.MachineSmall)

// groupWith is a network, a template and a group.
func groupWith(templateFields, fields string) string {
	return pt.VPC + `
resource "datadack_subnet" "app" {
  name              = "app"
  vpc_id            = datadack_vpc.main.id
  cidr              = "10.0.200.0/24"
  availability_zone = "ap-south-3a"
}
` + templateWith(small+templateFields) + `
resource "datadack_autoscaling_group" "web" {
  name               = "web"
  launch_template_id = datadack_launch_template.web.id
  subnet_ids         = [datadack_subnet.app.id]
  ` + fields + "\n}\n"
}

func vms(t *testing.T, s *datadacktest.Server, want int) resource.TestCheckFunc {
	return func(*terraform.State) error {
		if n := len(s.All("vm")); n != want {
			return fmt.Errorf("%d VMs, want %d", n, want)
		}
		return nil
	}
}

func importParts(name string, fields ...string) resource.ImportStateIdFunc {
	return func(st *terraform.State) (string, error) {
		var ids []string
		for _, f := range fields {
			ids = append(ids, st.RootModule().Resources[name].Primary.Attributes[f])
		}
		return strings.Join(ids, "/"), nil
	}
}

func TestLaunchTemplate(t *testing.T) {
	s := datadacktest.New(t)
	full := pt.VPC + `
resource "datadack_security_group" "web" {
  name   = "web"
  vpc_id = datadack_vpc.main.id
}
` + templateWith(small+`description = "the shop"
  security_group_ids = [datadack_security_group.web.id]
  user_data = "#!/bin/sh"
  boot_disk_gb = 40
  public_ip_type = "dynamic"
  data_disks = [{ size_gb = 20 }, { size_gb = 30, delete_with_vm = false }]`)
	var id string
	pt.Run(t, s,
		resource.TestStep{Config: templateWith(small), Check: pt.All(pt.Value(template, "version", "1"), pt.Value(template, "boot_disk_gb", "10"), pt.Value(template, "billing_cycle", "hourly"), pt.Value(template, "public_ip_type", "none"),
			func(st *terraform.State) error {
				id = st.RootModule().Resources[template].Primary.ID
				return nil
			})},
		// A change is a new version, and the id stays.
		resource.TestStep{Config: full, ConfigPlanChecks: pt.Will(template, plancheck.ResourceActionUpdate),
			Check: pt.All(pt.Value(template, "version", "2"), pt.Value(template, "boot_disk_gb", "40"), pt.Value(template, "data_disks.0.delete_with_vm", "true"), pt.Value(template, "data_disks.1.delete_with_vm", "false"),
				func(st *terraform.State) error { return resource.TestCheckResourceAttr(template, "id", id)(st) },
				func(*terraform.State) error {
					for _, v := range s.All("template") {
						if v["default_version"] != 2 {
							return fmt.Errorf("version 2 is not the default: %v", v)
						}
					}
					return nil
				})},
		resource.TestStep{ResourceName: template, ImportState: true, ImportStateVerify: true},
		resource.TestStep{Config: full + `
data "datadack_launch_template" "x" {
  name       = "web"
  depends_on = [datadack_launch_template.web]
}`, Check: pt.All(pt.Value("data.datadack_launch_template.x", "version", "2"), pt.Value("data.datadack_launch_template.x", "machine_type", datadacktest.MachineSmall))},
		// Version 1, whose id Terraform knows, is deleted in the console.
		resource.TestStep{Config: full, PreConfig: func() { s.Drop("template", id) }, Check: pt.Value(template, "version", "2")},
		// Everything optional can go again. The machine type may be the group's.
		resource.TestStep{Config: templateWith(""), Check: pt.All(pt.Value(template, "version", "3"), pt.Value(template, "boot_disk_gb", "10"), resource.TestCheckNoResourceAttr(template, "machine_type"), resource.TestCheckNoResourceAttr(template, "data_disks"))},
		// It is deleted, and somebody makes another one with its name.
		resource.TestStep{Config: templateWith(""), PlanOnly: true, ExpectNonEmptyPlan: true, PreConfig: func() {
			row := s.All("template")[0]
			for _, v := range s.All("template") {
				s.Drop("template", v["id"].(string))
			}
			row["id"], row["version"], row["default_version"] = "0f000000-0000-7000-8000-000000000001", 1, 1
			s.Put("template", row)
		}},
		resource.TestStep{Config: templateWith(""), ExpectError: pt.Matches("The name is in use")},
		resource.TestStep{Config: templateWith(""), PreConfig: func() { s.Drop("template", "0f000000-0000-7000-8000-000000000001") }},
	)
}

// The new version is made but cannot become the default.
func TestLaunchTemplateLeavesNoUnusedVersion(t *testing.T) {
	s := datadacktest.New(t)
	next := templateWith(small + "boot_disk_gb = 40")
	pt.Run(t, s,
		resource.TestStep{Config: templateWith(small)},
		resource.TestStep{Config: next, ExpectError: pt.Matches("not now"), PreConfig: func() {
			s.Inject(datadacktest.Fault{Method: "PUT", Path: "/api/v1/compute/autoscaling/launchtemplates/", Status: 409, Message: "not now"})
		}},
		resource.TestStep{Config: next, PreConfig: func() { pt.Only(t, s, "template") }, Check: pt.Value(template, "boot_disk_gb", "40")},
	)
}

func TestGroup(t *testing.T) {
	s := datadacktest.New(t)
	sizes := func(low, high int, more string) string {
		return groupWith("", fmt.Sprintf("min_size = %d\nmax_size = %d\n%s", low, high, more))
	}
	pt.Run(t, s,
		resource.TestStep{Config: sizes(1, 3, "desired_size = 2"), Check: pt.All(vms(t, s, 2), pt.Value(group, "health_check_type", "instance"), pt.Value(group, "region", "ap-south-3"),
			resource.TestCheckNoResourceAttr(group, "launch_template_version"))},
		resource.TestStep{ResourceName: group, ImportState: true, ImportStateVerify: true, ImportStateVerifyIgnore: []string{"desired_size"}},
		// Everything that can change does, in place.
		resource.TestStep{Config: sizes(0, 5, fmt.Sprintf(`desired_size = 3
			description = "the shop"
			machine_types = [%q, %q]
			target_group_ids = [datadack_target_group.web.id]
			health_check_type = "load_balancer"
			health_check_grace_seconds = 60
			cooldown_seconds = 30
			max_vm_lifetime_seconds = 86400
			termination_policies = ["NewestInstance", "Default"]
			zone_balance = "balanced_only"`, datadacktest.MachineLarge, datadacktest.MachineSmall)) + `
resource "datadack_target_group" "web" {
  name   = "web"
  vpc_id = datadack_vpc.main.id
  port   = 80
}
data "datadack_autoscaling_group" "x" {
  name       = "web"
  depends_on = [datadack_autoscaling_group.web]
}`, ConfigPlanChecks: pt.Will(group, plancheck.ResourceActionUpdate),
			Check: pt.All(vms(t, s, 3), pt.Value(group, "machine_types.0", datadacktest.MachineLarge), pt.Value(group, "max_vm_lifetime_seconds", "86400"),
				pt.Value("data.datadack_autoscaling_group.x", "vms.#", "3"), pt.Value("data.datadack_autoscaling_group.x", "desired_size", "3"), pt.Value("data.datadack_autoscaling_group.x", "subnet_ids.#", "1"))},
		// And back.
		resource.TestStep{Config: sizes(1, 3, "desired_size = 1"), Check: pt.All(vms(t, s, 1), resource.TestCheckNoResourceAttr(group, "description"), resource.TestCheckNoResourceAttr(group, "machine_types"),
			resource.TestCheckNoResourceAttr(group, "max_vm_lifetime_seconds"), pt.Value(group, "termination_policies.0", "OldestInstance"))},
	)
}

// Without desired_size, a policy's work is left alone.
func TestGroupLeavesScalingAlone(t *testing.T) {
	s := datadacktest.New(t)
	config := func(low int) string { return groupWith("", fmt.Sprintf("min_size = %d\nmax_size = 4", low)) }
	pt.Run(t, s,
		resource.TestStep{Config: config(1), Check: vms(t, s, 1)},
		resource.TestStep{Config: config(1), PlanOnly: true, PreConfig: func() { s.Change("asg", pt.Only(t, s, "asg"), datadacktest.Object{"desired_capacity": 3}) }},
		resource.TestStep{Config: config(2), Check: vms(t, s, 3)},
		resource.TestStep{Config: config(4), Check: vms(t, s, 4)},
	)
}

func TestNewTemplateVersionReplacesTheVMs(t *testing.T) {
	s := datadacktest.New(t)
	config := func(disk int, more string) string {
		return groupWith(fmt.Sprintf("boot_disk_gb = %d", disk), "min_size = 1\nmax_size = 2\nlaunch_template_version = datadack_launch_template.web.version\n"+more)
	}
	const refresh = "instance_refresh = { max_healthy_percent = 200 }"
	refreshes := func(want int) resource.TestCheckFunc {
		return func(*terraform.State) error {
			if n := len(s.All("refresh")); n != want {
				return fmt.Errorf("%d refreshes, want %d", n, want)
			}
			return nil
		}
	}
	pt.Run(t, s,
		resource.TestStep{Config: config(30, refresh), Check: refreshes(0)},
		resource.TestStep{Config: config(40, refresh), Check: pt.All(refreshes(1), pt.Value(group, "launch_template_version", "2"))},
		// It could not start. The next apply notices.
		resource.TestStep{Config: config(50, refresh), ExpectError: pt.Matches("not now"), PreConfig: func() {
			if vm := s.All("vm"); len(vm) != 1 || vm[0]["template_version"] != 2 {
				t.Errorf("not replaced: %v", vm)
			}
			s.Inject(datadacktest.Fault{Method: "POST", Path: "/api/v1/compute/autoscaling/" + pt.Only(t, s, "asg") + "/instance-refreshes", Status: 409, Message: "not now"})
		}},
		resource.TestStep{Config: config(50, refresh), Check: pt.All(refreshes(2), pt.Value(group, "launch_template_version", "3"))},
		// Without the block only new VMs follow.
		resource.TestStep{Config: config(60, ""), Check: pt.All(refreshes(2), pt.Value(group, "launch_template_version", "4"))},
	)
}

// With no room for one more VM and none to spare, DataDack would accept the
// change and give up after the apply.
func TestReplacementWithoutRoomIsRefused(t *testing.T) {
	config := func(disk int, fields, refresh string) string {
		return groupWith(fmt.Sprintf("boot_disk_gb = %d", disk), "min_size = 1\nlaunch_template_version = datadack_launch_template.web.version\n"+fields+"\ninstance_refresh = { "+refresh+" }")
	}
	const none, some = "min_healthy_percent = 100, max_healthy_percent = 200", "min_healthy_percent = 50"
	full := "max_size = 2\ndesired_size = 2"
	s := datadacktest.New(t)
	pt.Run(t, s,
		resource.TestStep{Config: config(30, full, none)},
		resource.TestStep{Config: config(40, full, none), PlanOnly: true, ExpectError: pt.Matches("the group has 2 of at most 2 VMs")},
		// Other changes are still fine.
		resource.TestStep{Config: config(30, full+"\ncooldown_seconds = 60", none)},
		resource.TestStep{Config: config(40, "max_size = 3\ndesired_size = 2", none), Check: pt.Value(group, "launch_template_version", "2")},
		resource.TestStep{Config: config(50, "max_size = 3\ndesired_size = 2", "min_healthy_percent = 100"), PlanOnly: true, ExpectError: pt.Matches("max_healthy_percent is 100")},
		resource.TestStep{Config: config(50, full, some), Check: pt.Value(group, "launch_template_version", "3")},
		// Without a size of its own, what the group has now counts.
		resource.TestStep{Config: config(60, "max_size = 2", none), PlanOnly: true, ExpectError: pt.Matches("the group has 2 of at most 2 VMs")},
	)
}

func TestFailedReplacementIsReported(t *testing.T) {
	ctx := t.Context()
	s := datadacktest.New(t)
	asg := s.Put("asg", datadacktest.Object{"name": "web"})
	key, err := datadack.NewAccessKey(datadacktest.AccessKey)
	if err != nil {
		t.Fatal(err)
	}
	c, err := datadack.New(datadack.Config{Credential: key, Endpoint: s.URL})
	if err != nil {
		t.Fatal(err)
	}
	g := &datadack.AutoScalingGroup{ID: asg, Name: "web", LaunchTemplateVersion: 2}
	report := func() string {
		var diags diag.Diagnostics
		autoscaling.ReportFailedRefresh(ctx, c, g, &diags)
		if diags.HasError() || diags.WarningsCount() > 1 {
			t.Errorf("%v", diags)
		}
		if len(diags) == 0 {
			return ""
		}
		return diags[0].Detail()
	}
	vm := s.Put("vm", datadacktest.Object{"asg_id": asg, "name": "web-1", "status": "running", "template_version": 1})
	s.Put("refresh", datadacktest.Object{"asg_id": asg, "status": "Failed", "target_template_version": 1, "reason": "old"})
	if got := report(); got != "" {
		t.Errorf("an earlier version's failure was reported: %s", got)
	}
	s.Put("refresh", datadacktest.Object{"asg_id": asg, "status": "Failed", "target_template_version": 2, "reason": "no room"})
	if got := report(); !strings.Contains(got, "no room") {
		t.Errorf("not reported: %q", got)
	}
	s.Change("vm", vm, datadacktest.Object{"template_version": 2})
	if got := report(); got != "" {
		t.Errorf("reported although every VM follows: %s", got)
	}
	s.Change("vm", vm, datadacktest.Object{"template_version": 1})
	s.Put("refresh", datadacktest.Object{"asg_id": asg, "status": "Successful", "target_template_version": 2})
	if got := report(); got != "" {
		t.Errorf("reported after a later success: %s", got)
	}
}

// VMs that do not start are no reason to delete the whole group.
func TestGroupWhoseVMsFail(t *testing.T) {
	s := datadacktest.New(t)
	config := func(low int) string {
		return groupWith("", fmt.Sprintf("min_size = %d\nmax_size = 2\ntimeouts = { create = \"2s\" }", low))
	}
	network, _, _ := strings.Cut(config(1), `resource "datadack_launch_template"`)
	pt.Run(t, s,
		resource.TestStep{Config: network},
		resource.TestStep{Config: config(1), PreConfig: func() { s.FailProvisioning("no host has room") }, Check: func(*terraform.State) error {
			if vm := s.All("vm")[0]; vm["status"] != "failed" {
				return fmt.Errorf("the VM is %v", vm["status"])
			}
			return nil
		}},
		resource.TestStep{Config: config(2), PreConfig: func() { s.FailProvisioning("") }, ConfigPlanChecks: pt.Will(group, plancheck.ResourceActionUpdate), Check: vms(t, s, 2)},
	)
}

func TestPolicyAndSchedule(t *testing.T) {
	s := datadacktest.New(t)
	config := func(target, cron string) string {
		return groupWith("", "min_size = 0\nmax_size = 4") + fmt.Sprintf(`
resource "datadack_autoscaling_policy" "cpu" {
  name                 = "cpu"
  autoscaling_group_id = datadack_autoscaling_group.web.id
  metric               = "cpu_used_pct"
  target_value         = %s
}
resource "datadack_autoscaling_policy" "busy" {
  name                 = "busy"
  autoscaling_group_id = datadack_autoscaling_group.web.id
  type                 = "simple_scaling"
  metric               = "ram_used_pct"
  target_value         = 80
  adjustment           = 2
}
resource "datadack_autoscaling_schedule" "morning" {
  name                 = "morning"
  autoscaling_group_id = datadack_autoscaling_group.web.id
  cron                 = %q
  time_zone            = "Asia/Kolkata"
  desired_size         = 0
}
`, target, cron)
	}
	pt.Run(t, s,
		resource.TestStep{Config: config("60", "0 9 * * 1-5"), Check: pt.All(pt.Value(policy, "type", "target_tracking"), pt.Value(policy, "scale_out_cooldown_seconds", "60"), pt.Value(schedule, "desired_size", "0"))},
		resource.TestStep{ResourceName: policy, ImportState: true, ImportStateVerify: true, ImportStateIdFunc: importParts(policy, "autoscaling_group_id", "id")},
		resource.TestStep{ResourceName: schedule, ImportState: true, ImportStateVerify: true, ImportStateIdFunc: importParts(schedule, "autoscaling_group_id", "id")},
		resource.TestStep{ResourceName: schedule, ImportState: true, ImportStateId: "one", ExpectError: pt.Matches("autoscaling_group_id/id")},
		resource.TestStep{Config: config("65.5", "30 9 * * *"), Check: pt.All(pt.Value(policy, "target_value", "65.5"), pt.Value(schedule, "cron", "30 9 * * *"))},
		resource.TestStep{Config: config("65.5", "30 9 * * *"), PreConfig: func() { s.Drop("schedule", pt.Only(t, s, "schedule")) }, ConfigPlanChecks: pt.Will(schedule, plancheck.ResourceActionCreate)},
	)
}

func TestMistakes(t *testing.T) {
	s := datadacktest.New(t)
	var steps []resource.TestStep
	inGroup := func(fields string) string { return groupWith("", fields) }
	for config, want := range map[string]string{
		inGroup("min_size = 3\nmax_size = 2"):                                        "min_size is above max_size",
		inGroup("min_size = 1\nmax_size = 2\ndesired_size = 3"):                      "from min_size to max_size",
		inGroup("min_size = 1\nmax_size = 2\nhealth_check_type = \"load_balancer\""): "needs target_group_ids",
		inGroup("min_size = 1\nmax_size = 2\ninstance_refresh = {}"):                 "launch_template_version",
		`resource "datadack_autoscaling_policy" "x" {
			name = "cpu"
			autoscaling_group_id = "x"
			metric = "CPU"
			target_value = 60
		}`: "value must be one of",
		`resource "datadack_autoscaling_policy" "x" {
			name = "cpu"
			autoscaling_group_id = "x"
			type = "simple_scaling"
			metric = "cpu_used_pct"
			target_value = 60
		}`: "adjustment is needed",
		`resource "datadack_autoscaling_policy" "x" {
			name = "cpu"
			autoscaling_group_id = "x"
			metric = "cpu_used_pct"
			target_value = 60.123
		}`: "at most two decimals",
		`resource "datadack_autoscaling_schedule" "x" {
			name = "cpu"
			autoscaling_group_id = "x"
			cron = "every day"
			desired_size = 1
		}`: "must have five fields",
		`resource "datadack_autoscaling_schedule" "x" {
			name = "cpu"
			autoscaling_group_id = "x"
			cron = "0 9 * * *"
		}`: "At least one",
	} {
		steps = append(steps, resource.TestStep{Config: config, ExpectError: pt.Matches(want), PlanOnly: true})
	}
	pt.Run(t, s, steps...)
}
