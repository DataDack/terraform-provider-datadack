// Package vpn has the resources that connect other networks and devices to a
// VPC.
package vpn

import (
	"context"

	datadack "github.com/DataDack/datadack-go"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	fw "github.com/DataDack/terraform-provider-datadack/internal/framework"
)

// asn are the AS numbers that a gateway can have. 23456 stands for others.
var asn = []validator.Int64{int64validator.Between(1, 4294967294), int64validator.NoneOf(23456)}

type gatewayResource struct{ fw.WithClient }

// NewGateway is the datadack_vpn_gateway resource.
func NewGateway() resource.Resource { return &gatewayResource{} }

var (
	_ fw.Resource                         = (*gatewayResource)(nil)
	_ resource.ResourceWithValidateConfig = (*gatewayResource)(nil)
)

type gatewayModel struct {
	ID              types.String   `tfsdk:"id"`
	Name            types.String   `tfsdk:"name"`
	VPCID           types.String   `tfsdk:"vpc_id"`
	Type            types.String   `tfsdk:"type"`
	NATGatewayID    types.String   `tfsdk:"nat_gateway_id"`
	BGPASN          types.Int64    `tfsdk:"bgp_asn"`
	ClientCIDR      types.String   `tfsdk:"client_cidr"`
	ListenPort      types.Int64    `tfsdk:"listen_port"`
	Protocol        types.String   `tfsdk:"protocol"`
	InternetRouting types.Bool     `tfsdk:"internet_routing"`
	PublicIP        types.String   `tfsdk:"public_ip"`
	Timeouts        timeouts.Value `tfsdk:"timeouts"`
}

func (m *gatewayModel) from(v *datadack.VPNGateway) {
	m.ID, m.Name, m.VPCID, m.Type = types.StringValue(v.ID), types.StringValue(v.Name), types.StringValue(v.VPCID), types.StringValue(v.Type)
	m.NATGatewayID, m.PublicIP = fw.OptionalString(v.NATGatewayID), fw.OptionalString(v.PublicIP)
	m.BGPASN = types.Int64Null() // the API gives one to every kind
	if v.Type == datadack.VPNSiteToSite {
		m.BGPASN = types.Int64Value(v.BGPASN)
	}
	m.ClientCIDR, m.ListenPort, m.Protocol = fw.OptionalString(v.ClientCIDR), fw.OptionalInt(v.ListenPort), fw.OptionalString(v.Protocol)
	m.InternetRouting = types.BoolValue(v.InternetRouting)
}

func (*gatewayResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_vpn_gateway"
}

func (*gatewayResource) Updatable() []string { return []string{"name", "internet_routing", "timeouts"} }

// number is an optional number that cannot change and that DataDack fills in.
func number(description string, rules ...validator.Int64) schema.Int64Attribute {
	return schema.Int64Attribute{MarkdownDescription: description + " Changing it replaces the resource.", Optional: true, Computed: true,
		PlanModifiers: []planmodifier.Int64{int64planmodifier.RequiresReplaceIfConfigured(), int64planmodifier.UseStateForUnknown()}, Validators: rules}
}

func (*gatewayResource) Schema(ctx context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "The end of a VPN in a VPC. It reaches the whole VPC, and security groups decide what each VM accepts. A VPC can have one of each type.\n\n" +
			"- `site_to_site` joins another network, such as an office: add a `datadack_customer_gateway` and a `datadack_vpn_connection`.\n" +
			"- `wireguard` and `openvpn` let single devices in: add a `datadack_vpn_user` for each. These two are billed for every hour they exist.",
		Attributes: map[string]schema.Attribute{
			"id":     fw.ID(),
			"name":   fw.RequiredName("VPN gateway"),
			"vpc_id": fw.Fixed("The VPC to reach."),
			"type":   fw.Fixed("`site_to_site`, `wireguard` or `openvpn`.", stringvalidator.OneOf(datadack.VPNSiteToSite, datadack.VPNWireGuard, datadack.VPNOpenVPN)),
			"nat_gateway_id": fw.Replaced("The public `datadack_nat_gateway` of the VPC on whose address the VPN listens. " +
				"When left out, the VPN listens on the address of the VPC's router. That costs nothing extra, but the address can change if DataDack has to rebuild the router."),
			"bgp_asn":     number("The AS number of DataDack's side, for `site_to_site`. 64512 when left out.", asn...),
			"client_cidr": fw.OptionalFixed("The range that devices get their addresses from, /16 to /28 and outside the VPC's, for `wireguard` and `openvpn`. DataDack picks one when left out.", fw.IPv4CIDR()),
			"listen_port": number("The port that devices connect to. 51820 for `wireguard` and 1194 for `openvpn` when left out.", int64validator.Between(1, 65535), int64validator.NoneOf(500, 4500)),
			"protocol":    fw.OptionalFixed("`udp` or `tcp`, for `openvpn`. `udp` when left out.", stringvalidator.OneOf("udp", "tcp")),
			"internet_routing": schema.BoolAttribute{
				MarkdownDescription: "Whether devices send all their traffic through the VPN, also what is for the internet, which it leaves for from the NAT gateway's address. " +
					"False by default, and each `datadack_vpn_user` can differ. It needs `nat_gateway_id`, and is billed by the hours that users are connected and by the data.",
				Optional: true, Computed: true, Default: booldefault.StaticBool(false),
			},
			"public_ip": fw.Computed("The address that the other side connects to."),
			"timeouts":  fw.Timeouts(ctx),
		},
	}
}

func (*gatewayResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var m gatewayModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() || m.Type.IsUnknown() || m.Type.IsNull() {
		return
	}
	kind := m.Type.ValueString()
	devices := kind != datadack.VPNSiteToSite
	for _, f := range []struct {
		name  string
		value attr.Value
		fits  bool
	}{
		{"bgp_asn", m.BGPASN, !devices}, {"client_cidr", m.ClientCIDR, devices}, {"listen_port", m.ListenPort, devices}, {"protocol", m.Protocol, kind == datadack.VPNOpenVPN},
	} {
		if !f.fits && !f.value.IsNull() {
			resp.Diagnostics.AddAttributeError(path.Root(f.name), "Not for this type", "A "+kind+" gateway has no "+f.name+".")
		}
	}
	if !m.InternetRouting.ValueBool() {
		return
	}
	if !devices {
		resp.Diagnostics.AddAttributeError(path.Root("internet_routing"), "Not for this type", "Only wireguard and openvpn gateways can route internet traffic.")
	} else if m.NATGatewayID.IsNull() {
		resp.Diagnostics.AddAttributeError(path.Root("internet_routing"), "Internet routing needs a NAT gateway", "Internet traffic leaves from the address of a NAT gateway. Set nat_gateway_id.")
	}
}

func (r *gatewayResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var m gatewayModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := fw.Limit(ctx, &resp.Diagnostics, fw.CreateTimeout, m.Timeouts.Create)
	defer cancel()
	v, err := r.Client.VPNs.CreateGateway(ctx, datadack.VPNGatewayCreate{
		Name: m.Name.ValueString(), VPCID: m.VPCID.ValueString(), Type: m.Type.ValueString(), NATGatewayID: m.NATGatewayID.ValueString(),
		BGPASN: m.BGPASN.ValueInt64(), ClientCIDR: m.ClientCIDR.ValueString(), ListenPort: int(m.ListenPort.ValueInt64()), Protocol: m.Protocol.ValueString(),
		InternetRouting: m.InternetRouting.ValueBool(),
	})
	if err != nil {
		fw.AddError(&resp.Diagnostics, "create the VPN gateway", err)
		return
	}
	m.from(v)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
	if v, err = r.Client.VPNs.WaitGateway(ctx, v.ID); err != nil {
		fw.AddError(&resp.Diagnostics, "create the VPN gateway", err)
		return
	}
	m.from(v)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *gatewayResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var m gatewayModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	v, err := r.Client.VPNs.GetGateway(ctx, m.ID.ValueString())
	if datadack.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		fw.AddError(&resp.Diagnostics, "read the VPN gateway", err)
		return
	}
	m.from(v)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *gatewayResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var m, old gatewayModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &old)...)
	if resp.Diagnostics.HasError() {
		return
	}
	in := datadack.VPNGatewayUpdate{Name: m.Name.ValueString()}
	if fw.Changed(m.InternetRouting, old.InternetRouting) {
		in.InternetRouting = m.InternetRouting.ValueBoolPointer()
	}
	v, err := r.Client.VPNs.UpdateGateway(ctx, m.ID.ValueString(), in)
	if err != nil {
		fw.AddError(&resp.Diagnostics, "update the VPN gateway", err)
		return
	}
	m.from(v)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

// connected is what would lose its access together with a gateway.
func (r *gatewayResource) connected(ctx context.Context, id string) ([]datadack.Content, error) {
	v, err := r.Client.VPNs.GetGateway(ctx, id)
	if err != nil {
		return nil, err
	}
	var out []datadack.Content
	if v.Type == datadack.VPNSiteToSite {
		rows, err := r.Client.VPNs.Connections(ctx)
		for _, c := range rows {
			if c.VPNGatewayID == id && c.Status != datadack.StatusDeleting {
				out = append(out, datadack.Content{Kind: "vpn_connections", ID: c.ID, Name: c.Name})
			}
		}
		return out, err
	}
	rows, err := r.Client.VPNs.Users(ctx, id)
	for _, u := range rows {
		if u.Status != "revoked" {
			out = append(out, datadack.Content{Kind: "vpn_users", ID: u.ID, Name: u.Name})
		}
	}
	return out, err
}

func (r *gatewayResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var m gatewayModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := fw.Limit(ctx, &resp.Diagnostics, fw.DeleteTimeout, m.Timeouts.Delete)
	defer cancel()
	id := m.ID.ValueString()
	if !fw.Empty(ctx, &resp.Diagnostics, "VPN gateway", id, r.connected) {
		return
	}
	err := r.Client.VPNs.DeleteGateway(ctx, id)
	if err == nil {
		err = r.Client.VPNs.WaitGatewayGone(ctx, id)
	}
	if err != nil {
		fw.AddError(&resp.Diagnostics, "delete the VPN gateway", err)
	}
}

func (*gatewayResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
