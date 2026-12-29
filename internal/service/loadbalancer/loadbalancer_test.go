package loadbalancer_test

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
	balancer   = "datadack_load_balancer.web"
	listener   = "datadack_load_balancer_listener.http"
	rule       = "datadack_load_balancer_listener_rule.blog"
	targets    = "datadack_target_group.web"
	attachment = "datadack_target_group_attachment.web"
)

const network = pt.VPC + `
resource "datadack_subnet" "app" {
  count             = 2
  name              = "app"
  vpc_id            = datadack_vpc.main.id
  cidr              = "10.0.${count.index}.0/24"
  availability_zone = "ap-south-3a"
}
resource "datadack_security_group" "web" {
  name   = "web"
  vpc_id = datadack_vpc.main.id
}
`

func balancerWith(fields string) string {
	return network + `
resource "datadack_load_balancer" "web" {
  type      = "application"
  subnet_id = datadack_subnet.app[0].id
  ` + fields + "\n}\n"
}

func targetGroup(name, fields string) string {
	return fmt.Sprintf(`
resource "datadack_target_group" %q {
  name   = %q
  vpc_id = datadack_vpc.main.id
  %s
}
`, name, name, fields)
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

func TestLoadBalancer(t *testing.T) {
	s := datadacktest.New(t)
	hourly := "name = \"web\"\nbilling_cycle = \"hourly\"\nsecurity_group_ids = [datadack_security_group.web.id]"
	pt.Run(t, s,
		resource.TestStep{Config: balancerWith(`name = "web"`), Check: pt.All(pt.Value(balancer, "billing_cycle", "monthly"), resource.TestCheckResourceAttrSet(balancer, "dns_name"),
			resource.TestCheckResourceAttrSet(balancer, "public_ip"), resource.TestCheckNoResourceAttr(balancer, "security_group_ids"))},
		resource.TestStep{ResourceName: balancer, ImportState: true, ImportStateVerify: true},
		resource.TestStep{Config: balancerWith("name = \"front\"\nsecurity_group_ids = [datadack_security_group.web.id]\nextra_subnet_ids = [datadack_subnet.app[1].id]") + `
data "datadack_load_balancer" "x" {
  name       = "front"
  depends_on = [datadack_load_balancer.web]
}`, ConfigPlanChecks: pt.Will(balancer, plancheck.ResourceActionUpdate),
			Check: pt.All(pt.Value(balancer, "name", "front"), pt.Value("data.datadack_load_balancer.x", "extra_subnet_ids.#", "1"), pt.Value("data.datadack_load_balancer.x", "security_group_ids.#", "1"))},
		resource.TestStep{Config: balancerWith(`name = "web"`), ConfigPlanChecks: pt.Will(balancer, plancheck.ResourceActionUpdate),
			Check: pt.All(resource.TestCheckNoResourceAttr(balancer, "security_group_ids"), resource.TestCheckNoResourceAttr(balancer, "extra_subnet_ids"))},
		resource.TestStep{Config: balancerWith(hourly), ConfigPlanChecks: pt.Will(balancer, plancheck.ResourceActionReplace), Check: pt.Value(balancer, "billing_cycle", "hourly")},
		resource.TestStep{Config: balancerWith(hourly), PreConfig: func() { s.Drop("lb", pt.Only(t, s, "lb")) }, ConfigPlanChecks: pt.Will(balancer, plancheck.ResourceActionCreate)},
		// A listener that somebody added in the console would go with it.
		resource.TestStep{Config: balancerWith(hourly), Destroy: true, ExpectError: pt.Matches("HTTP:81"), PreConfig: func() {
			s.Put("listener", datadacktest.Object{"id": "extra", "load_balancer_id": pt.Only(t, s, "lb"), "protocol": "HTTP", "port": 81})
		}},
		resource.TestStep{Config: balancerWith(hourly), PreConfig: func() { s.Drop("listener", "extra") }},
	)
}

func TestListenersRulesAndTargets(t *testing.T) {
	s := datadacktest.New(t)
	config := func(port int, to, hosts, groupFields string) string {
		return balancerWith(`name = "web"`) + targetGroup("web", groupFields) + targetGroup("blog", "port = 81") + fmt.Sprintf(`
resource "datadack_load_balancer_listener" "http" {
  load_balancer_id = datadack_load_balancer.web.id
  protocol         = "HTTP"
  port             = %d
  target_group_id  = datadack_target_group.%s.id
}
resource "datadack_load_balancer_listener_rule" "blog" {
  load_balancer_id = datadack_load_balancer.web.id
  listener_id      = datadack_load_balancer_listener.http.id
  priority         = 10
  hosts            = %s
  target_group_id  = datadack_target_group.blog.id
}
resource "datadack_vm" "web" {
  name         = "web"
  machine_type = %q
  image_id     = %q
  subnet_id    = datadack_subnet.app[0].id
}
resource "datadack_target_group_attachment" "web" {
  target_group_id = datadack_target_group.web.id
  vm_id           = datadack_vm.web.id
}
resource "datadack_target_group_attachment" "address" {
  target_group_id = datadack_target_group.web.id
  ip_address      = "10.0.0.9"
  port            = 82
}
`, port, to, hosts, datadacktest.MachineSmall, datadacktest.ImageUbuntu2404)
	}
	first := config(80, "web", `["blog.example.com"]`, "port = 8080")
	pt.Run(t, s,
		resource.TestStep{Config: first, Check: pt.All(pt.Value(attachment, "port", "8080"), pt.Value(targets, "protocol", "HTTP"), pt.Value(targets, "health_check_path", "/healthz"), resource.TestCheckNoResourceAttr(attachment, "ip_address"))},
		resource.TestStep{ResourceName: listener, ImportState: true, ImportStateVerify: true, ImportStateIdFunc: importParts(listener, "load_balancer_id", "id")},
		resource.TestStep{ResourceName: rule, ImportState: true, ImportStateVerify: true, ImportStateIdFunc: importParts(rule, "load_balancer_id", "listener_id", "id")},
		resource.TestStep{ResourceName: targets, ImportState: true, ImportStateVerify: true},
		resource.TestStep{ResourceName: attachment, ImportState: true, ImportStateVerify: true, ImportStateIdFunc: importParts(attachment, "target_group_id", "id")},
		resource.TestStep{Config: config(80, "blog", `["*.example.com", "blog.example.org"]`, `port = 8080
			algorithm = "ip_hash"
			health_check_path = "/"
			health_check_interval_seconds = 10
			healthy_threshold = 2
			unhealthy_threshold = 5
			proxy_protocol = true`) + `
data "datadack_target_group" "x" {
  name       = "web"
  depends_on = [datadack_target_group.web]
}`, ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
			plancheck.ExpectResourceAction(listener, plancheck.ResourceActionUpdate), plancheck.ExpectResourceAction(rule, plancheck.ResourceActionUpdate),
			plancheck.ExpectResourceAction(targets, plancheck.ResourceActionUpdate), plancheck.ExpectResourceAction(attachment, plancheck.ResourceActionNoop)}},
			Check: pt.All(pt.Value(rule, "hosts.#", "2"), pt.Value("data.datadack_target_group.x", "algorithm", "ip_hash"), pt.Value("data.datadack_target_group.x", "proxy_protocol", "true"))},
		// Back to what DataDack would pick, and another port, which moves the rule along.
		resource.TestStep{Config: config(8000, "web", `["blog.example.com"]`, "port = 8080"), ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
			plancheck.ExpectResourceAction(listener, plancheck.ResourceActionReplace), plancheck.ExpectResourceAction(rule, plancheck.ResourceActionReplace)}},
			Check: pt.All(pt.Value(targets, "proxy_protocol", "false"), pt.Value(targets, "algorithm", "round_robin"))},
		resource.TestStep{Config: config(8000, "web", `["blog.example.com"]`, "port = 8080"), ConfigPlanChecks: pt.Will(attachment, plancheck.ResourceActionCreate), PreConfig: func() {
			for _, o := range s.All("target") {
				s.Drop("target", o["id"].(string))
			}
		}},
	)
}

func TestMistakes(t *testing.T) {
	s := datadacktest.New(t)
	var steps []resource.TestStep
	of := func(kind, fields string) string { return fmt.Sprintf("resource %q \"x\" {\n%s\n}", kind, fields) }
	for config, want := range map[string]string{
		of("datadack_load_balancer", "name = \"web\"\ntype = \"application\"\nsubnet_id = \"a\"\nextra_subnet_ids = [\"a\"]"):                                              "named twice",
		of("datadack_load_balancer", "name = \"web\"\ntype = \"internal\"\nsubnet_id = \"a\""):                                                                             "value must be one of",
		of("datadack_load_balancer_listener", "load_balancer_id = \"a\"\nprotocol = \"HTTPS\"\nport = 443\ntarget_group_id = \"a\""):                                       "needs certificate_id",
		of("datadack_load_balancer_listener", "load_balancer_id = \"a\"\nprotocol = \"TCP\"\nport = 443\ntarget_group_id = \"a\"\ncertificate_id = \"a\""):                 "has no certificate",
		of("datadack_load_balancer_listener_rule", "load_balancer_id = \"a\"\nlistener_id = \"a\"\npriority = 1\nhosts = [\"Shop.example.com\"]\ntarget_group_id = \"a\""): "must be in lower case",
		of("datadack_target_group", "name = \"web\"\nvpc_id = \"a\"\nport = 80\nhealth_check_path = \"healthz\""):                                                          "must begin with /",
		of("datadack_target_group_attachment", "target_group_id = \"a\"\nvm_id = \"a\"\nip_address = \"10.0.0.1\""):                                                        "2 attributes specified",
	} {
		steps = append(steps, resource.TestStep{Config: config, ExpectError: pt.Matches(want), PlanOnly: true})
	}
	pt.Run(t, s, steps...)
}

func TestLoadBalancerThatFailsToStart(t *testing.T) {
	s := datadacktest.New(t)
	pt.Run(t, s,
		resource.TestStep{Config: network},
		resource.TestStep{Config: balancerWith(`name = "web"`), PreConfig: func() { s.FailProvisioning("no address is left") }, ExpectError: pt.Matches("no address is left")},
		resource.TestStep{Config: balancerWith(`name = "web"`), PreConfig: func() { s.FailProvisioning("") }, ConfigPlanChecks: pt.Will(balancer, plancheck.ResourceActionReplace)},
	)
}
