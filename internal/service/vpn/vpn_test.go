package vpn_test

import (
	"regexp"
	"testing"

	"github.com/DataDack/datadack-go/datadacktest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	pt "github.com/DataDack/terraform-provider-datadack/internal/providertest"
)

const name = "datadack_vpn_gateway.one"

func gateway(kind, fields, more string) string {
	return pt.VPC + `
resource "datadack_subnet" "public" {
  name              = "public"
  vpc_id            = datadack_vpc.main.id
  cidr              = "10.0.0.0/24"
  availability_zone = "ap-south-3a"
}
resource "datadack_nat_gateway" "out" {
  name      = "out"
  subnet_id = datadack_subnet.public.id
}
resource "datadack_vpn_gateway" "one" {
  name   = "vpn"
  vpc_id = datadack_vpc.main.id
  type   = "` + kind + `"
  ` + fields + "\n}\n" + more
}

const throughNAT = "nat_gateway_id = datadack_nat_gateway.out.id\n"

func user(fields string) string {
	return `
resource "datadack_vpn_user" "laptop" {
  vpn_gateway_id = datadack_vpn_gateway.one.id
  name           = "laptop"
  ` + fields + "\n}\n"
}

func imported(s *terraform.State) (string, error) {
	u := s.RootModule().Resources["datadack_vpn_user.laptop"].Primary
	return u.Attributes["vpn_gateway_id"] + "/" + u.ID, nil
}

func TestGatewayForDevices(t *testing.T) {
	const laptop = "datadack_vpn_user.laptop"
	routes := func(cidr string) resource.TestCheckFunc {
		return resource.TestMatchResourceAttr(laptop, "configuration", regexp.MustCompile("AllowedIPs = "+regexp.QuoteMeta(cidr)))
	}
	pt.Run(t, datadacktest.New(t),
		// The fake fails the test if a gateway would create a NAT gateway.
		resource.TestStep{Config: gateway("openvpn", "", user("")), Check: pt.All(pt.Value(name, "listen_port", "1194"), pt.Value(name, "protocol", "udp"),
			resource.TestCheckResourceAttrSet(name, "public_ip"), resource.TestCheckNoResourceAttr(name, "bgp_asn"), pt.Value(laptop, "internet_routing", "inherit"), routes("10.0.0.0/16"))},
		resource.TestStep{ResourceName: name, ImportState: true, ImportStateVerify: true},
		resource.TestStep{Config: gateway("openvpn", throughNAT, user("")), ConfigPlanChecks: pt.Will(name, plancheck.ResourceActionDestroyBeforeCreate),
			Check: resource.TestCheckResourceAttrPair(name, "public_ip", "datadack_nat_gateway.out", "public_ip")},
		resource.TestStep{ResourceName: laptop, ImportState: true, ImportStateVerify: true, ImportStateIdFunc: imported},
		resource.TestStep{Config: gateway("openvpn", throughNAT, user(`internet_routing = "on"`)), ConfigPlanChecks: pt.Will(laptop, plancheck.ResourceActionUpdate), Check: routes("0.0.0.0/0")},
		resource.TestStep{Config: gateway("openvpn", throughNAT+"internet_routing = true", user("")), ConfigPlanChecks: pt.Will(name, plancheck.ResourceActionUpdate), Check: routes("0.0.0.0/0")},
		resource.TestStep{Config: gateway("openvpn", throughNAT+"internet_routing = true", user(`public_key = "`+key+`"`)), ExpectError: pt.Matches("Only WireGuard users have a public key")},
	)
}

const key = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="

func TestWireGuard(t *testing.T) {
	s := datadacktest.New(t)
	pt.Run(t, s,
		resource.TestStep{Config: gateway("wireguard", "client_cidr = \"100.110.0.0/24\"\nlisten_port = 5555", user(`public_key = "`+key+`"`)),
			Check: pt.All(pt.Value(name, "client_cidr", "100.110.0.0/24"), pt.Value(name, "listen_port", "5555"), resource.TestCheckNoResourceAttr(name, "protocol"), pt.Value("datadack_vpn_user.laptop", "public_key", key))},
		// A user that was added in the console keeps the gateway.
		resource.TestStep{PreConfig: func() {
			s.Put("vpnuser", datadacktest.Object{"id": "someone", "gateway_id": pt.Only(t, s, "vpngateway"), "name": "phone", "status": "active"})
		}, Config: pt.VPC, ExpectError: pt.Matches("vpn user phone")},
		resource.TestStep{PreConfig: func() { s.Drop("vpnuser", "someone") }, Config: pt.VPC},
	)
}

func office(fields string) string {
	return `
resource "datadack_customer_gateway" "office" {
  name      = "office"
  public_ip = "198.51.100.7"
  bgp_asn   = 65010
}
resource "datadack_vpn_connection" "office" {
  name                = "office"
  vpn_gateway_id      = datadack_vpn_gateway.one.id
  customer_gateway_id = datadack_customer_gateway.office.id
  ` + fields + "\n}\n"
}

func TestConnection(t *testing.T) {
	const conn, customer = "datadack_vpn_connection.office", "datadack_customer_gateway.office"
	static := `remote_cidrs = ["192.168.0.0/24"]`
	s := datadacktest.New(t)
	secret := func(want string) resource.TestCheckFunc {
		return func(*terraform.State) error {
			if got := s.All("vpnconnection")[0]["secret"]; got != want {
				t.Errorf("the secret is %v, want %s", got, want)
			}
			return nil
		}
	}
	pt.Run(t, s,
		resource.TestStep{Config: gateway("site_to_site", "", office(static)), Check: pt.All(pt.Value(name, "bgp_asn", "64512"), resource.TestCheckNoResourceAttr(name, "listen_port"),
			resource.TestCheckResourceAttrSet(conn, "shared_secret"), pt.Value(conn, "inside_cidr", "169.254.100.0/30"))},
		resource.TestStep{ResourceName: conn, ImportState: true, ImportStateVerify: true, ImportStateVerifyIgnore: []string{"shared_secret"}},
		resource.TestStep{ResourceName: customer, ImportState: true, ImportStateVerify: true},
		resource.TestStep{Config: gateway("site_to_site", "", office("remote_cidrs = [\"192.168.0.0/24\", \"192.168.1.0/24\"]\nshared_secret = \"our.own.secret\"")),
			ConfigPlanChecks: pt.Will(conn, plancheck.ResourceActionUpdate), Check: pt.All(pt.Value(conn, "remote_cidrs.#", "2"), secret("our.own.secret"))},
		// Leaving the secret out again keeps it.
		resource.TestStep{Config: gateway("site_to_site", "", office(static)), Check: pt.All(pt.Value(conn, "shared_secret", "our.own.secret"), secret("our.own.secret"))},
		resource.TestStep{Config: gateway("site_to_site", "", office(`routing_type = "bgp"`)), ConfigPlanChecks: pt.Will(conn, plancheck.ResourceActionDestroyBeforeCreate),
			Check: resource.TestCheckNoResourceAttr(conn, "remote_cidrs.#")},
	)
}

func TestMistakes(t *testing.T) {
	for want, config := range map[string]string{
		"A wireguard gateway has no bgp_asn":        gateway("wireguard", "bgp_asn = 65000", ""),
		"A wireguard gateway has no protocol":       gateway("wireguard", `protocol = "tcp"`, ""),
		"A site_to_site gateway has no listen_port": gateway("site_to_site", "listen_port = 5000", ""),
		"Internet routing needs a NAT gateway":      gateway("wireguard", "internet_routing = true", ""),
		"Only wireguard and openvpn gateways":       gateway("site_to_site", throughNAT+"internet_routing = true", ""),
		"Static routing needs your networks":        gateway("site_to_site", "", office("")),
		"With BGP your router announces":            gateway("site_to_site", "", office("routing_type = \"bgp\"\nremote_cidrs = [\"192.168.0.0/24\"]")),
		"not start with 0":                          gateway("site_to_site", "", office("remote_cidrs = [\"192.168.0.0/24\"]\nshared_secret = \"0nogood.secret\"")),
	} {
		t.Run(want, func(t *testing.T) {
			pt.Run(t, datadacktest.New(t), resource.TestStep{Config: config, PlanOnly: true, ExpectError: pt.Matches(want)})
		})
	}
}
