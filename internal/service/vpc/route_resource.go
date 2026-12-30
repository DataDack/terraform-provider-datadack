package vpc

import (
	"context"

	datadack "github.com/DataDack/datadack-go"
	"github.com/hashicorp/terraform-plugin-framework-validators/resourcevalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	fw "github.com/DataDack/terraform-provider-datadack/internal/framework"
)

type routeResource struct{ fw.WithClient }

// NewRoute is the datadack_route resource.
func NewRoute() resource.Resource { return &routeResource{} }

var (
	_ fw.Resource                           = (*routeResource)(nil)
	_ resource.ResourceWithConfigValidators = (*routeResource)(nil)
	_ resource.ResourceWithValidateConfig   = (*routeResource)(nil)
)

type routeModel struct {
	ID              types.String `tfsdk:"id"`
	RouteTableID    types.String `tfsdk:"route_table_id"`
	DestinationCIDR types.String `tfsdk:"destination_cidr"`
	NATGatewayID    types.String `tfsdk:"nat_gateway_id"`
	VPCPeeringID    types.String `tfsdk:"vpc_peering_id"`
	VMID            types.String `tfsdk:"vm_id"`
}

const everywhere = "0.0.0.0/0"

func (m *routeModel) target() datadack.RouteTarget {
	switch {
	case !m.NATGatewayID.IsNull():
		return datadack.RouteTarget{Type: datadack.RouteNATGateway, ID: m.NATGatewayID.ValueString()}
	case !m.VPCPeeringID.IsNull():
		return datadack.RouteTarget{Type: datadack.RoutePeering, ID: m.VPCPeeringID.ValueString()}
	}
	return datadack.RouteTarget{Type: datadack.RouteVM, ID: m.VMID.ValueString()}
}

func (m *routeModel) from(v *datadack.Route) {
	only := func(kind string) types.String {
		if v.Type == kind {
			return types.StringValue(v.RouteTarget.ID)
		}
		return types.StringNull()
	}
	m.ID, m.RouteTableID, m.DestinationCIDR = types.StringValue(v.ID), types.StringValue(v.RouteTableID), types.StringValue(v.DestinationCIDR)
	m.NATGatewayID, m.VPCPeeringID, m.VMID = only(datadack.RouteNATGateway), only(datadack.RoutePeering), only(datadack.RouteVM)
}

func (*routeResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_route"
}

func (*routeResource) Updatable() []string {
	return []string{"nat_gateway_id", "vpc_peering_id", "vm_id"}
}

func (*routeResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	to := func(description string) schema.StringAttribute {
		return schema.StringAttribute{MarkdownDescription: description + " Give exactly one of `nat_gateway_id`, `vpc_peering_id` and `vm_id`.", Optional: true}
	}
	resp.Schema = schema.Schema{
		MarkdownDescription: "Sends the traffic for one destination, from the subnets of a route table, somewhere. The most specific route that matches wins.",
		Attributes: map[string]schema.Attribute{
			"id":               fw.ID(),
			"route_table_id":   fw.Fixed("The route table."),
			"destination_cidr": fw.Fixed("The IPv4 range that the traffic is for, outside the VPC's own. `0.0.0.0/0` is the internet.", fw.IPv4CIDR()),
			"nat_gateway_id":   to("The `datadack_nat_gateway` to send it to. Only for `0.0.0.0/0`."),
			"vpc_peering_id":   to("The `datadack_vpc_peering` to send it through."),
			"vm_id":            to("The `datadack_vm` of the VPC to send it to, such as a firewall. Not for `0.0.0.0/0`."),
		},
	}
}

func (*routeResource) ConfigValidators(context.Context) []resource.ConfigValidator {
	return []resource.ConfigValidator{resourcevalidator.ExactlyOneOf(path.MatchRoot("nat_gateway_id"), path.MatchRoot("vpc_peering_id"), path.MatchRoot("vm_id"))}
}

func (*routeResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var m routeModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() || m.DestinationCIDR.IsNull() || m.DestinationCIDR.IsUnknown() {
		return
	}
	switch internet := m.DestinationCIDR.ValueString() == everywhere; {
	case !internet && !m.NATGatewayID.IsNull():
		resp.Diagnostics.AddAttributeError(path.Root("destination_cidr"), "A NAT gateway takes all internet traffic", "The destination of a route to a NAT gateway must be "+everywhere+".")
	case internet && m.NATGatewayID.IsNull():
		resp.Diagnostics.AddAttributeError(path.Root("destination_cidr"), "Only a NAT gateway leads to the internet", "A route to a peering or a VM needs a destination that is narrower than "+everywhere+".")
	}
}

func (r *routeResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var m routeModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	v, err := r.Client.RouteTables.AddRoute(ctx, m.RouteTableID.ValueString(), datadack.RouteInput{DestinationCIDR: m.DestinationCIDR.ValueString(), RouteTarget: m.target()})
	if err != nil {
		fw.AddError(&resp.Diagnostics, "add the route", err)
		return
	}
	m.from(v)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *routeResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var m routeModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	v, err := r.Client.RouteTables.GetRoute(ctx, m.RouteTableID.ValueString(), m.ID.ValueString())
	if datadack.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		fw.AddError(&resp.Diagnostics, "read the route", err)
		return
	}
	m.from(v)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *routeResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var m routeModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	v, err := r.Client.RouteTables.SetRouteTarget(ctx, m.RouteTableID.ValueString(), m.ID.ValueString(), m.target())
	if err != nil {
		fw.AddError(&resp.Diagnostics, "change the route", err)
		return
	}
	m.from(v)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *routeResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var m routeModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.Client.RouteTables.DeleteRoute(ctx, m.RouteTableID.ValueString(), m.ID.ValueString()); err != nil {
		fw.AddError(&resp.Diagnostics, "delete the route", err)
	}
}

func (*routeResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	fw.ImportParts(ctx, req, resp, "route_table_id", "id")
}
