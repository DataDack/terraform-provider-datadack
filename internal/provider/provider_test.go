package provider_test

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/DataDack/datadack-go/datadacktest"
	"github.com/hashicorp/terraform-plugin-testing/config"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	pt "github.com/DataDack/terraform-provider-datadack/internal/providertest"
)

func TestSettings(t *testing.T) {
	s := datadacktest.New(t)
	const read = `data "datadack_availability_zones" "all" {}`
	key := "sk_wrongwrongwrongwrongwrongwrongwrong"
	pt.Run(t, s,
		resource.TestStep{Config: `provider "datadack" { access_key = "not a key" }` + "\n" + read, ExpectError: pt.Matches("The DataDack access key is not valid")},
		resource.TestStep{Config: `provider "datadack" { access_key = "` + key + `" }` + "\n" + read, ExpectError: pt.Matches("invalid access key")},
		resource.TestStep{Config: `provider "datadack" { endpoint = "http://example.com" }` + "\n" + read, ExpectError: pt.Matches("settings are not valid")},
		resource.TestStep{Config: `provider "datadack" { account_id = "` + datadacktest.AccountID + `" }` + "\n" + read},
	)
}

func TestMissingKey(t *testing.T) {
	const read = `data "datadack_availability_zones" "all" {}`
	pt.RunWithKey(t, datadacktest.New(t), "", resource.TestStep{Config: read, ExpectError: pt.Matches("Set the environment variable DATADACK_ACCESS_KEY")})
}

// Mistakes are reported by the plan, before anything is created.
func TestMistakesAreFoundByThePlan(t *testing.T) {
	s := datadacktest.New(t)
	var steps []resource.TestStep
	for config, want := range map[string]string{
		strings.Replace(pt.VPC, "10.0.0.0/16", "10.0.0.5/16", 1):                                                   `Write "10.0.0.5/16" as "10.0.0.0/16"`,
		strings.Replace(pt.VPC, "10.0.0.0/16", "2001:db8::/32", 1):                                                 "not an IPv4 network",
		strings.Replace(pt.VPC, "10.0.0.0/16", "10.0.0.0", 1):                                                      "is not a network",
		pt.Rule("direction = \"inbound\"\nprotocol = \"tcp\""):                                                     "Exactly one of these attributes must be configured",
		pt.Rule("direction = \"inbound\"\nprotocol = \"tcp\"\nfrom_port = 80\ncidr = \"0.0.0.0/0\""):               "These attributes must be configured together",
		pt.Rule("direction = \"inbound\"\nprotocol = \"all\"\nfrom_port = 80\nto_port = 80\ncidr = \"0.0.0.0/0\""): "Ports need tcp or udp",
		pt.Rule("direction = \"inbound\"\nprotocol = \"tcp\"\nfrom_port = 90\nto_port = 80\ncidr = \"0.0.0.0/0\""): "The port range is backwards",
		pt.Rule("direction = \"inbound\"\nprotocol = \"tcp\"\nicmp_type = 8\ncidr = \"0.0.0.0/0\""):                "An ICMP type needs icmp or icmpv6",
		pt.Rule("direction = \"sideways\"\nprotocol = \"tcp\"\ncidr = \"0.0.0.0/0\""):                              `value must be one of: ["inbound" "outbound"]`,
	} {
		steps = append(steps, resource.TestStep{Config: config, ExpectError: pt.Matches(want), PlanOnly: true})
	}
	pt.Run(t, s, steps...)
	for _, r := range s.Requests() {
		if !strings.HasPrefix(r, "GET ") {
			t.Errorf("a plan sent %s", r)
		}
	}
}

// Somebody changes or deletes things in the console. The next plan shows it
// and the next apply puts it right.
func TestChangesInTheConsoleAreFound(t *testing.T) {
	s := datadacktest.New(t)
	config := pt.Rule("direction = \"inbound\"\nprotocol = \"all\"\ncidr = \"10.0.0.0/8\"")
	id := func(kind, name string) string {
		for _, o := range s.All(kind) {
			if o["name"] == name || kind == "rule" && o["direction"] == "inbound" {
				return o["id"].(string)
			}
		}
		t.Fatalf("no %s %s", kind, name)
		return ""
	}
	pt.Run(t, s,
		resource.TestStep{Config: config},
		resource.TestStep{Config: config, PreConfig: func() { s.Change("vpc", id("vpc", "shop"), datadacktest.Object{"name": "renamed"}) },
			ConfigPlanChecks: pt.Will("datadack_vpc.main", plancheck.ResourceActionUpdate), Check: pt.Value("datadack_vpc.main", "name", "shop")},
		resource.TestStep{Config: config, PreConfig: func() { s.Drop("rule", id("rule", "")) },
			ConfigPlanChecks: pt.Will("datadack_security_group_rule.one", plancheck.ResourceActionCreate)},
		resource.TestStep{Config: config, PreConfig: func() { s.Drop("rule", id("rule", "")); s.Drop("group", id("group", "web")) },
			ConfigPlanChecks: pt.Will("datadack_security_group.web", plancheck.ResourceActionCreate)},
	)
}

// The connection drops after DataDack did the work. Nothing may be made twice.
func TestLostAnswers(t *testing.T) {
	s := datadacktest.New(t)
	for _, path := range []string{"vpc/networks", "vpc/subnets", "vpc/securitygroups", "vpc/staticips", "compute/sshkeys", "compute/diskstorage", "compute/instances"} {
		s.Inject(datadacktest.Fault{Method: http.MethodPost, Path: "/api/v1/" + path, Lose: true})
		s.Inject(datadacktest.Fault{Method: http.MethodDelete, Path: "/api/v1/" + path, Lose: true})
	}
	pt.Run(t, s, resource.TestStep{
		Config: pt.Rule("direction = \"inbound\"\nprotocol = \"all\"\ncidr = \"10.0.0.0/8\"") + `
			resource "datadack_subnet" "front" {
				vpc_id = datadack_vpc.main.id
				cidr = "10.0.1.0/24"
				availability_zone = "ap-south-3a"
			}
			resource "datadack_ssh_key" "me" {
				name = "me"
				public_key = "ssh-ed25519 AAAA"
			}
			resource "datadack_static_ip" "web" {
				name = "web"
				region = "ap-south-3"
			}
			resource "datadack_disk" "data" {
				name = "data"
				size_gb = 10
				availability_zone = "ap-south-3a"
			}` + pt.VM("allow_stopping_vm = true"),
		Check: func(*terraform.State) error {
			for kind, want := range map[string]int{"vpc": 1, "subnet": 1, "group": 2, "rule": 2, "key": 1, "ip": 1, "disk": 2, "vm": 1} { // with the VPC's default group and its rule, and the boot disk
				if got := len(s.All(kind)); got != want {
					return fmt.Errorf("%d of %s, want %d", got, kind, want)
				}
			}
			return nil
		},
	})
}

func TestLostAnswersOfGroupsAndLoadBalancers(t *testing.T) {
	for example, paths := range map[string][]string{
		"autoscaling_policy":     {"autoscaling/launchtemplates", "autoscaling"},
		"load_balancer_listener": {"loadbalancer/targetgroups", "loadbalancer"},
	} {
		t.Run(example, func(t *testing.T) {
			s := datadacktest.New(t)
			for _, path := range paths {
				for range 2 { // the thing itself, and what hangs off it
					s.Inject(datadacktest.Fault{Method: http.MethodPost, Path: "/api/v1/compute/" + path, Lose: true})
				}
				s.Inject(datadacktest.Fault{Method: http.MethodDelete, Path: "/api/v1/compute/" + path, Lose: true})
			}
			config, err := os.ReadFile("../../examples/resources/datadack_" + example + "/resource.tf")
			if err != nil {
				t.Fatal(err)
			}
			pt.Run(t, s, resource.TestStep{Config: string(config), Check: func(*terraform.State) error {
				for _, kind := range []string{"template", "asg", "policy", "vm", "lb", "tg"} {
					if n := len(s.All(kind)); n > 1 {
						return fmt.Errorf("%d of %s", n, kind)
					}
				}
				return nil
			}})
		})
	}
}

func TestDataSources(t *testing.T) {
	s := datadacktest.New(t)
	base := pt.VPC + `
		resource "datadack_subnet" "front" {
			name = "front"
			vpc_id = datadack_vpc.main.id
			cidr = "10.0.1.0/24"
			availability_zone = "ap-south-3a"
		}
		resource "datadack_security_group" "web" {
			name = "web"
			vpc_id = datadack_vpc.main.id
		}
`
	var checks []resource.TestCheckFunc
	lookups := `
		data "datadack_availability_zones" "all" { region = "ap-south-3" }
		data "datadack_availability_zones" "none" { region = "mars" }
`
	for kind, from := range map[string]string{"vpc": "main", "subnet": "front", "security_group": "web"} {
		for _, by := range []string{"id", "name"} {
			lookups += fmt.Sprintf("data \"datadack_%s\" \"by_%s\" { %s = datadack_%s.%s.%s }\n", kind, by, by, kind, from, by)
			other := map[string]string{"id": "name", "name": "id"}[by]
			checks = append(checks, resource.TestCheckResourceAttrPair("data.datadack_"+kind+".by_"+by, other, "datadack_"+kind+"."+from, other))
		}
	}
	checks = append(checks, pt.Value("data.datadack_availability_zones.all", "codes.0", "ap-south-3a"),
		pt.Value("data.datadack_availability_zones.all", "zones.1.region_name", "Test region"),
		pt.Value("data.datadack_availability_zones.none", "codes.#", "0"),
		pt.Value("data.datadack_subnet.by_id", "availability_zone", "ap-south-3a"))
	pt.Run(t, s,
		resource.TestStep{Config: base + lookups, Check: pt.All(checks...)},
		resource.TestStep{Config: base + `data "datadack_vpc" "x" { name = "nothing" }`, ExpectError: pt.Matches(`there is no VPC named "nothing"`)},
		resource.TestStep{Config: base + `data "datadack_vpc" "x" { name = "shop" }`, ExpectError: pt.Matches("2 VPCs are named"), PreConfig: func() {
			s.Put("vpc", datadacktest.Object{"id": "twin", "name": "shop"})
		}},
		resource.TestStep{Config: base, PreConfig: func() { s.Drop("vpc", "twin") }},
	)
}

// The examples are what people copy, so they must work as they are.
func TestExamplesWork(t *testing.T) {
	read := func(path string) string {
		b, err := os.ReadFile(filepath.Join("../../examples", path))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	folders := func(kind string) []string {
		rows, err := filepath.Glob("../../examples/" + kind + "/*")
		if err != nil || len(rows) == 0 {
			t.Fatalf("no examples of %s: %v", kind, err)
		}
		for i := range rows {
			rows[i] = filepath.Base(rows[i])
		}
		return rows
	}
	for _, name := range folders("resources") {
		t.Run(name, func(t *testing.T) {
			step := resource.TestStep{Config: read("resources/" + name + "/resource.tf")}
			if name == "datadack_certificate" {
				certificate, key := pt.Certificate(t, "www.example.com")
				step.ConfigVariables = config.Variables{"certificate": config.StringVariable(certificate), "private_key": config.StringVariable(key)}
			}
			pt.Run(t, datadacktest.New(t), step)
		})
	}
	// Data sources find what the resources' examples made.
	base := read("resources/datadack_vm/resource.tf") + read("resources/datadack_static_ip/resource.tf") + read("resources/datadack_disk/resource.tf")
	for _, name := range folders("data-sources") {
		base := base
		if _, err := os.Stat("../../examples/resources/" + name); err == nil {
			base = read("resources/" + name + "/resource.tf")
		}
		t.Run(name, func(t *testing.T) {
			pt.Run(t, datadacktest.New(t), resource.TestStep{Config: base},
				resource.TestStep{Config: base + strings.Replace(read("data-sources/"+name+"/data-source.tf"), `"datadack_image" "ubuntu"`, `"datadack_image" "looked_up"`, 1)})
		})
	}
}
