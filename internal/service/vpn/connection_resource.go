package vpn

import (
	"context"
	"regexp"

	datadack "github.com/DataDack/datadack-go"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	fw "github.com/DataDack/terraform-provider-datadack/internal/framework"
)

type connectionResource struct{ fw.WithClient }

// NewConnection is the datadack_vpn_connection resource.
func NewConnection() resource.Resource { return &connectionResource{} }

var (
	_ fw.Resource                         = (*connectionResource)(nil)
	_ resource.ResourceWithValidateConfig = (*connectionResource)(nil)
)

type connectionModel struct {
	ID                types.String   `tfsdk:"id"`
	Name              types.String   `tfsdk:"name"`
	VPNGatewayID      types.String   `tfsdk:"vpn_gateway_id"`
	CustomerGatewayID types.String   `tfsdk:"customer_gateway_id"`
	RoutingType       types.String   `tfsdk:"routing_type"`
	RemoteCIDRs       types.Set      `tfsdk:"remote_cidrs"`
	SharedSecret      types.String   `tfsdk:"shared_secret"`
	InsideCIDR        types.String   `tfsdk:"inside_cidr"`
	Timeouts          timeouts.Value `tfsdk:"timeouts"`
}

// from leaves out the secret, which the API shows only once.
func (m *connectionModel) from(v *datadack.VPNConnection) {
	m.ID, m.Name, m.VPNGatewayID = types.StringValue(v.ID), types.StringValue(v.Name), types.StringValue(v.VPNGatewayID)
	m.CustomerGatewayID, m.RoutingType = types.StringValue(v.CustomerGatewayID), types.StringValue(v.RoutingType)
	m.RemoteCIDRs, m.InsideCIDR = fw.SetOf(v.RemoteCIDRs), fw.OptionalString(v.Tunnel.InsideCIDR)
	if m.SharedSecret.IsUnknown() {
		m.SharedSecret = fw.OptionalString(v.SharedSecret)
	}
}

func (*connectionResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_vpn_connection"
}

func (*connectionResource) Updatable() []string {
	return []string{"name", "remote_cidrs", "shared_secret", "timeouts"}
}

func (*connectionResource) Schema(ctx context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "An encrypted tunnel (IPsec, IKEv2) between a `site_to_site` `datadack_vpn_gateway` and your own router. " +
			"The resource is ready when DataDack's side is; the tunnel comes up once you have set up your router too. " +
			"The console has a configuration to download for common makes.",
		Attributes: map[string]schema.Attribute{
			"id":                  fw.ID(),
			"name":                fw.RequiredName("VPN connection"),
			"vpn_gateway_id":      fw.Fixed("DataDack's side, a gateway of the type `site_to_site`."),
			"customer_gateway_id": fw.Fixed("Your side. A VPN gateway can have one connection to each public address."),
			"routing_type": schema.StringAttribute{
				MarkdownDescription: "`static`, the default, to list your networks in `remote_cidrs`, or `bgp` when your router announces them. Changing it replaces the resource.",
				Optional:            true, Computed: true, Default: stringdefault.StaticString(datadack.RoutingStatic),
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
				Validators:    []validator.String{stringvalidator.OneOf(datadack.RoutingStatic, datadack.RoutingBGP)},
			},
			"remote_cidrs": fw.OptionalSet("Your networks on the other side, for `static` routing. They must not overlap the VPC's range.", setvalidator.ValueStringsAre(fw.IPv4CIDR())),
			"shared_secret": schema.StringAttribute{
				MarkdownDescription: "The secret that both sides know, 8 to 64 letters, digits, dots and underscores, not starting with 0. DataDack makes a strong one when left out. " +
					"It is kept in the state. After an import it is unknown until you set one.",
				Optional: true, Computed: true, Sensitive: true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
				Validators: []validator.String{stringvalidator.RegexMatches(regexp.MustCompile(`^[A-Za-z1-9._][A-Za-z0-9._]{7,63}$`),
					"must be 8 to 64 letters, digits, dots and underscores, and not start with 0")},
			},
			"inside_cidr": fw.Computed("The small network inside the tunnel. DataDack has its first address and your router its second."),
			"timeouts":    fw.TimeoutsWithUpdate(ctx),
		},
	}
}

func (*connectionResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var m connectionModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() || m.RoutingType.IsUnknown() {
		return
	}
	switch bgp := m.RoutingType.ValueString() == datadack.RoutingBGP; {
	case bgp && !m.RemoteCIDRs.IsNull():
		resp.Diagnostics.AddAttributeError(path.Root("remote_cidrs"), "Not for BGP", "With BGP your router announces its networks. Leave out remote_cidrs.")
	case !bgp && m.RemoteCIDRs.IsNull():
		resp.Diagnostics.AddAttributeError(path.Root("remote_cidrs"), "Static routing needs your networks", "List them in remote_cidrs, or set routing_type to \"bgp\".")
	}
}

func (r *connectionResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var m connectionModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := fw.Limit(ctx, &resp.Diagnostics, fw.CreateTimeout, m.Timeouts.Create)
	defer cancel()
	v, err := r.Client.VPNs.CreateConnection(ctx, datadack.VPNConnectionCreate{
		Name: m.Name.ValueString(), VPNGatewayID: m.VPNGatewayID.ValueString(), CustomerGatewayID: m.CustomerGatewayID.ValueString(),
		RoutingType: m.RoutingType.ValueString(), SharedSecret: m.SharedSecret.ValueString(), RemoteCIDRs: fw.Strings(m.RemoteCIDRs),
	})
	if err != nil {
		fw.AddError(&resp.Diagnostics, "create the VPN connection", err)
		return
	}
	m.from(v)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
	if v, err = r.Client.VPNs.WaitConnection(ctx, v.ID); err != nil {
		fw.AddError(&resp.Diagnostics, "create the VPN connection", err)
		return
	}
	m.from(v)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *connectionResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var m connectionModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	v, err := r.Client.VPNs.GetConnection(ctx, m.ID.ValueString())
	if datadack.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		fw.AddError(&resp.Diagnostics, "read the VPN connection", err)
		return
	}
	m.from(v)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *connectionResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var m, old connectionModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &old)...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := fw.Limit(ctx, &resp.Diagnostics, fw.UpdateTimeout, m.Timeouts.Update)
	defer cancel()
	// Only what changed: a secret or a network that is sent restarts the tunnel.
	in := datadack.VPNConnectionUpdate{Name: m.Name.ValueString()}
	if !m.SharedSecret.Equal(old.SharedSecret) { // "" when it is unknown
		in.SharedSecret = m.SharedSecret.ValueString()
	}
	if !m.RemoteCIDRs.Equal(old.RemoteCIDRs) {
		in.RemoteCIDRs = fw.Strings(m.RemoteCIDRs)
	}
	v, err := r.Client.VPNs.UpdateConnection(ctx, m.ID.ValueString(), in)
	if err != nil {
		fw.AddError(&resp.Diagnostics, "update the VPN connection", err)
		return
	}
	m.from(v)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
	if in.SharedSecret == "" && in.RemoteCIDRs == nil {
		return
	}
	if v, err = r.Client.VPNs.WaitConnection(ctx, v.ID); err != nil {
		fw.AddError(&resp.Diagnostics, "update the VPN connection", err)
		return
	}
	m.from(v)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *connectionResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var m connectionModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := fw.Limit(ctx, &resp.Diagnostics, fw.DeleteTimeout, m.Timeouts.Delete)
	defer cancel()
	err := r.Client.VPNs.DeleteConnection(ctx, m.ID.ValueString())
	if err == nil {
		err = r.Client.VPNs.WaitConnectionGone(ctx, m.ID.ValueString())
	}
	if err != nil {
		fw.AddError(&resp.Diagnostics, "delete the VPN connection", err)
	}
}

func (*connectionResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
