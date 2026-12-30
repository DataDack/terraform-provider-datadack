package vpc_test

import (
	"testing"

	datadack "github.com/DataDack/datadack-go"
	"github.com/DataDack/datadack-go/datadacktest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"

	pt "github.com/DataDack/terraform-provider-datadack/internal/providertest"
)

func subnet(name, cidr string) string {
	return `
resource "datadack_subnet" "` + name + `" {
  name              = "` + name + `"
  vpc_id            = datadack_vpc.main.id
  cidr              = "` + cidr + `"
  availability_zone = "ap-south-3a"
}
`
}

func gateway(fields string) string {
	return pt.VPC + subnet("public", "10.0.0.0/24") + `
resource "datadack_nat_gateway" "out" {
  subnet_id = datadack_subnet.public.id
  ` + fields + "\n}\n"
}

const reserved = `
resource "datadack_static_ip" "out" {
  name   = "out"
  region = "ap-south-3"
}
`

func TestNATGateway(t *testing.T) {
	const name = "datadack_nat_gateway.out"
	s := datadacktest.New(t)
	pt.Run(t, s,
		resource.TestStep{Config: gateway(`name = "out"`), Check: pt.All(pt.Value(name, "enabled", "true"), resource.TestCheckResourceAttrSet(name, "public_ip"), resource.TestCheckResourceAttrSet(name, "static_ip_id"))},
		resource.TestStep{ResourceName: name, ImportState: true, ImportStateVerify: true},
		resource.TestStep{Config: gateway("name = \"exit\"\nenabled = false"), ConfigPlanChecks: pt.Will(name, plancheck.ResourceActionUpdate), Check: pt.Value(name, "enabled", "false")},
		resource.TestStep{Config: gateway("name = \"exit\"\nenabled = false\nstatic_ip_id = datadack_static_ip.out.id") + reserved, ConfigPlanChecks: pt.Will(name, plancheck.ResourceActionDestroyBeforeCreate),
			Check: pt.All(pt.Value(name, "enabled", "false"), resource.TestCheckResourceAttrPair(name, "public_ip", "datadack_static_ip.out", "ip_address"))},
		// Without a gateway in the way, the address is free to be deleted.
		resource.TestStep{Config: gateway("name = \"exit\"\nconnectivity = \"private\""), Check: resource.TestCheckNoResourceAttr(name, "public_ip")},
	)
}

func TestPrivateNATGatewayWithAddress(t *testing.T) {
	pt.Run(t, datadacktest.New(t), resource.TestStep{Config: gateway("name = \"out\"\nconnectivity = \"private\"\nstatic_ip_id = \"x\""), PlanOnly: true, ExpectError: pt.Matches("has no public address")})
}

func TestFailedNATGatewayIsReplaced(t *testing.T) {
	s := datadacktest.New(t)
	pt.Run(t, s,
		resource.TestStep{Config: pt.VPC + subnet("public", "10.0.0.0/24")},
		resource.TestStep{PreConfig: func() { s.FailProvisioning("no address is free") }, Config: gateway(`name = "out"`), ExpectError: pt.Matches("no address is free")},
		resource.TestStep{PreConfig: func() { s.FailProvisioning("") }, Config: gateway(`name = "out"`),
			ConfigPlanChecks: pt.Will("datadack_nat_gateway.out", plancheck.ResourceActionDestroyBeforeCreate)},
	)
}

func routed(tables string) string {
	return gateway(`name = "out"`) + subnet("app", "10.0.1.0/24") + subnet("db", "10.0.2.0/24") + tables
}

const private = `
resource "datadack_route_table" "private" {
  name       = "private"
  vpc_id     = datadack_vpc.main.id
  subnet_ids = [datadack_subnet.app.id, datadack_subnet.db.id]
}
`

const internet = `
resource "datadack_route" "internet" {
  route_table_id   = datadack_route_table.private.id
  destination_cidr = "0.0.0.0/0"
  nat_gateway_id   = datadack_nat_gateway.out.id
}
`

func TestRouteTable(t *testing.T) {
	const table, route = "datadack_route_table.private", "datadack_route.internet"
	s := datadacktest.New(t)
	pt.Run(t, s,
		resource.TestStep{Config: routed(private + internet), Check: pt.Value(table, "subnet_ids.#", "2")},
		resource.TestStep{ResourceName: table, ImportState: true, ImportStateVerify: true},
		resource.TestStep{ResourceName: route, ImportState: true, ImportStateVerify: true, ImportStateIdFunc: pair(table, route, "id")},
		// One subnet moves to another table in the same apply.
		resource.TestStep{Config: routed(`
resource "datadack_route_table" "private" {
  name       = "private"
  vpc_id     = datadack_vpc.main.id
  subnet_ids = [datadack_subnet.app.id]
}
resource "datadack_route_table" "db" {
  name       = "db"
  vpc_id     = datadack_vpc.main.id
  subnet_ids = [datadack_subnet.db.id]
}
` + internet), ConfigPlanChecks: pt.Will(table, plancheck.ResourceActionUpdate), Check: pt.All(pt.Value(table, "subnet_ids.#", "1"), pt.Value("datadack_route_table.db", "subnet_ids.#", "1"))},
		resource.TestStep{Config: routed(`
resource "datadack_route_table" "private" {
  name   = "private"
  vpc_id = datadack_vpc.main.id
}
` + internet), Check: resource.TestCheckNoResourceAttr(table, "subnet_ids.#")},
	)
}

func TestRouteTableWithForeignRouteStays(t *testing.T) {
	s := datadacktest.New(t)
	var foreign string
	pt.Run(t, s,
		resource.TestStep{Config: routed(private)},
		resource.TestStep{PreConfig: func() {
			for _, o := range s.All("table") {
				if o["name"] == "private" {
					foreign = s.Put("route", datadacktest.Object{"route_table_id": o["id"], "destination_cidr": "10.9.0.0/16", "target_type": datadack.RouteVM, "target_id": "x", "status": "active"})
				}
			}
		}, Config: routed(""), ExpectError: pt.Matches("to 10.9.0.0/16")},
		resource.TestStep{PreConfig: func() { s.Drop("route", foreign) }, Config: routed("")},
	)
}

func TestRouteTargets(t *testing.T) {
	const name = "datadack_route.one"
	config := func(route string) string {
		return peered("auto_accept = true") + subnet("app", "10.0.1.0/24") + `
data "datadack_route_table" "main" {
  vpc_id = datadack_vpc.main.id
}
resource "datadack_vm" "firewall" {
  name              = "firewall"
  machine_type      = "dd.compute.8"
  image_id          = "` + datadacktest.ImageUbuntu2404 + `"
  availability_zone = "ap-south-3a"
  subnet_id         = datadack_subnet.app.id
}
resource "datadack_route" "one" {
  route_table_id   = data.datadack_route_table.main.id
  destination_cidr = "10.1.0.0/16"
  ` + route + "\n}\n"
	}
	pt.Run(t, datadacktest.New(t),
		resource.TestStep{Config: config("vpc_peering_id = datadack_vpc_peering.one.id"), Check: resource.TestCheckResourceAttrPair(name, "vpc_peering_id", "datadack_vpc_peering.one", "id")},
		resource.TestStep{Config: config("vm_id = datadack_vm.firewall.id"), ConfigPlanChecks: pt.Will(name, plancheck.ResourceActionUpdate),
			Check: pt.All(resource.TestCheckNoResourceAttr(name, "vpc_peering_id"), resource.TestCheckResourceAttrPair(name, "vm_id", "datadack_vm.firewall", "id"))},
	)
}

func TestRouteMistakes(t *testing.T) {
	for fields, want := range map[string]string{
		"destination_cidr = \"0.0.0.0/0\"":                                          "one of these attributes",
		"destination_cidr = \"10.1.0.0/16\"\nnat_gateway_id = \"x\"":                "must be 0.0.0.0/0",
		"destination_cidr = \"0.0.0.0/0\"\nvm_id = \"x\"":                           "narrower than 0.0.0.0/0",
		"destination_cidr = \"10.1.0.0/16\"\nvm_id = \"x\"\nvpc_peering_id = \"y\"": "one of these attributes",
	} {
		t.Run(want, func(t *testing.T) {
			pt.Run(t, datadacktest.New(t), resource.TestStep{Config: "resource \"datadack_route\" \"one\" {\n  route_table_id = \"t\"\n" + fields + "\n}", PlanOnly: true, ExpectError: pt.Matches(want)})
		})
	}
}

func TestRoutingLookups(t *testing.T) {
	pt.Run(t, datadacktest.New(t), resource.TestStep{Config: routed(private + `
data "datadack_route_table" "main" {
  vpc_id = datadack_vpc.main.id
}
data "datadack_route_table" "named" {
  vpc_id = datadack_vpc.main.id
  name   = datadack_route_table.private.name
}
data "datadack_route_table" "id" {
  id = datadack_route_table.private.id
}
data "datadack_nat_gateway" "out" {
  name = datadack_nat_gateway.out.name
}
data "datadack_nat_gateway" "id" {
  id = datadack_nat_gateway.out.id
}
`), Check: pt.All(pt.Value("data.datadack_route_table.main", "is_main", "true"), pt.Value("data.datadack_route_table.named", "is_main", "false"),
		resource.TestCheckResourceAttrPair("data.datadack_route_table.named", "id", "datadack_route_table.private", "id"),
		pt.Value("data.datadack_route_table.id", "name", "private"),
		resource.TestCheckResourceAttrPair("data.datadack_nat_gateway.out", "id", "datadack_nat_gateway.out", "id"),
		resource.TestCheckResourceAttrPair("data.datadack_nat_gateway.id", "public_ip", "datadack_nat_gateway.out", "public_ip"))},
		resource.TestStep{Config: `data "datadack_route_table" "main" { vpc_id = "0a000000-0000-7000-8000-0000000000ff" }`, ExpectError: pt.Matches("There is no VPC")})
}
