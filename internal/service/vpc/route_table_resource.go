package vpc

import (
	"context"

	datadack "github.com/DataDack/datadack-go"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	fw "github.com/DataDack/terraform-provider-datadack/internal/framework"
)

type routeTableResource struct{ fw.WithClient }

// NewRouteTable is the datadack_route_table resource.
func NewRouteTable() resource.Resource { return &routeTableResource{} }

var _ fw.Resource = (*routeTableResource)(nil)

type routeTableModel struct {
	ID        types.String `tfsdk:"id"`
	Name      types.String `tfsdk:"name"`
	VPCID     types.String `tfsdk:"vpc_id"`
	SubnetIDs types.Set    `tfsdk:"subnet_ids"`
}

func (m *routeTableModel) from(v *datadack.RouteTable) {
	m.ID, m.Name, m.VPCID, m.SubnetIDs = types.StringValue(v.ID), types.StringValue(v.Name), types.StringValue(v.VPCID), fw.SetOf(v.SubnetIDs())
}

func (*routeTableResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_route_table"
}

func (*routeTableResource) Updatable() []string { return []string{"subnet_ids"} }

func (*routeTableResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Decides where the traffic of some subnets goes. Traffic inside the VPC always stays there; `datadack_route` adds the rest.\n\n" +
			"Every VPC comes with a main route table, which its other subnets use. It is not one of these: find it with the `datadack_route_table` data source to add routes to it.",
		Attributes: map[string]schema.Attribute{
			"id":     fw.ID(),
			"name":   fw.Fixed("The route table's name, 1 to 128 characters.", stringvalidator.LengthBetween(1, 128)),
			"vpc_id": fw.Fixed("The VPC it is in."),
			"subnet_ids": fw.OptionalSet("All subnets that use this table. A subnet can be in one table only. " +
				"Those that are taken out, or that somebody else put in, go back to the VPC's main table."),
		},
	}
}

func (r *routeTableResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var m routeTableModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	subnets := fw.Strings(m.SubnetIDs)
	v, err := r.Client.RouteTables.Create(ctx, datadack.RouteTableCreate{Name: m.Name.ValueString(), VPCID: m.VPCID.ValueString()})
	if err != nil {
		fw.AddError(&resp.Diagnostics, "create the route table", err)
		return
	}
	m.from(v)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
	if len(subnets) == 0 {
		return
	}
	if err := r.setSubnets(ctx, &m, subnets); err != nil {
		fw.AddError(&resp.Diagnostics, "give the subnets their route table", err)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *routeTableResource) setSubnets(ctx context.Context, m *routeTableModel, ids []string) error {
	id := m.ID.ValueString()
	if err := r.Client.RouteTables.SetSubnets(ctx, id, ids); err != nil {
		return err
	}
	m.SubnetIDs = fw.SetOf(ids)
	return nil
}

func (r *routeTableResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var m routeTableModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	v, err := r.Client.RouteTables.Get(ctx, m.ID.ValueString())
	if datadack.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		fw.AddError(&resp.Diagnostics, "read the route table", err)
		return
	}
	m.from(v)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *routeTableResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var m routeTableModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.setSubnets(ctx, &m, fw.Strings(m.SubnetIDs)); err != nil {
		fw.AddError(&resp.Diagnostics, "give the subnets their route table", err)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

// routes are what a table holds besides the route that every table has.
func (r *routeTableResource) routes(ctx context.Context, id string) ([]datadack.Content, error) {
	v, err := r.Client.RouteTables.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	var out []datadack.Content
	for _, route := range v.Routes {
		if route.Type != datadack.RouteLocal {
			out = append(out, datadack.Content{Kind: "routes", ID: route.ID, Name: "to " + route.DestinationCIDR})
		}
	}
	return out, nil
}

func (r *routeTableResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var m routeTableModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() || !fw.Empty(ctx, &resp.Diagnostics, "route table", m.ID.ValueString(), r.routes) {
		return
	}
	if err := r.Client.RouteTables.Delete(ctx, m.ID.ValueString()); err != nil {
		fw.AddError(&resp.Diagnostics, "delete the route table", err)
	}
}

func (*routeTableResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
