package vpc

import (
	"context"
	"slices"

	datadack "github.com/DataDack/datadack-go"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	fw "github.com/DataDack/terraform-provider-datadack/internal/framework"
)

type routeTableData struct{ fw.DataWithClient }

// NewRouteTableData is the datadack_route_table data source.
func NewRouteTableData() datasource.DataSource { return &routeTableData{} }

type routeTableFields struct {
	ID        types.String `tfsdk:"id"`
	VPCID     types.String `tfsdk:"vpc_id"`
	Name      types.String `tfsdk:"name"`
	IsMain    types.Bool   `tfsdk:"is_main"`
	SubnetIDs types.Set    `tfsdk:"subnet_ids"`
}

func (*routeTableData) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_route_table"
}

func (*routeTableData) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Finds a route table by id, or in a VPC: its main table, or the one with a name.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{MarkdownDescription: "The id of the route table. Give this or `vpc_id`.", Optional: true, Computed: true,
				Validators: []validator.String{stringvalidator.ExactlyOneOf(path.MatchRoot("id"), path.MatchRoot("vpc_id"))}},
			"vpc_id": schema.StringAttribute{MarkdownDescription: "The VPC to look in. Give this or `id`.", Optional: true, Computed: true},
			"name": schema.StringAttribute{MarkdownDescription: "The exact name, together with `vpc_id`. The VPC's main table when left out.", Optional: true, Computed: true,
				Validators: []validator.String{stringvalidator.AlsoRequires(path.MatchRoot("vpc_id"))}},
			"is_main":    schema.BoolAttribute{MarkdownDescription: "Whether it is the VPC's main table, which the subnets without one of their own use.", Computed: true},
			"subnet_ids": schema.SetAttribute{MarkdownDescription: "The subnets that were given this table.", ElementType: types.StringType, Computed: true},
		},
	}
}

func (d *routeTableData) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var m routeTableFields
	resp.Diagnostics.Append(req.Config.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var v *datadack.RouteTable
	var err error
	if m.VPCID.IsNull() {
		v, err = d.Client.RouteTables.Get(ctx, m.ID.ValueString())
	} else {
		var rows []datadack.RouteTable
		if rows, err = d.Client.RouteTables.List(ctx, m.VPCID.ValueString()); err == nil {
			if m.Name.IsNull() {
				i := slices.IndexFunc(rows, func(t datadack.RouteTable) bool { return t.IsMain })
				if i < 0 {
					resp.Diagnostics.AddError("Could not find the route table", "There is no VPC "+m.VPCID.ValueString()+" in this account.")
					return
				}
				v = &rows[i]
			} else {
				v, err = fw.One(rows, "route table", m.Name.ValueString(), func(v datadack.RouteTable) (string, string) { return v.Name, v.ID })
			}
		}
	}
	if err != nil {
		fw.AddError(&resp.Diagnostics, "find the route table", err)
		return
	}
	m = routeTableFields{types.StringValue(v.ID), types.StringValue(v.VPCID), types.StringValue(v.Name), types.BoolValue(v.IsMain), fw.SetOf(v.SubnetIDs())}
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

type natGatewayData struct{ fw.DataWithClient }

// NewNATGatewayData is the datadack_nat_gateway data source.
func NewNATGatewayData() datasource.DataSource { return &natGatewayData{} }

type natGatewayFields struct {
	ID           types.String `tfsdk:"id"`
	Name         types.String `tfsdk:"name"`
	VPCID        types.String `tfsdk:"vpc_id"`
	SubnetID     types.String `tfsdk:"subnet_id"`
	Connectivity types.String `tfsdk:"connectivity"`
	PublicIP     types.String `tfsdk:"public_ip"`
}

func (*natGatewayData) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_nat_gateway"
}

func (*natGatewayData) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Finds a NAT gateway by id or by name.",
		Attributes: map[string]schema.Attribute{
			"id":           fw.LookupID("NAT gateway"),
			"name":         fw.LookupName("NAT gateway"),
			"vpc_id":       fw.Found("The VPC it is in."),
			"subnet_id":    fw.Found("The subnet it is in."),
			"connectivity": fw.Found("`public` or `private`."),
			"public_ip":    fw.Found("The address that its traffic leaves from."),
		},
	}
}

func (d *natGatewayData) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var m natGatewayFields
	resp.Diagnostics.Append(req.Config.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var v *datadack.NATGateway
	var err error
	if m.Name.IsNull() {
		v, err = d.Client.NATGateways.Get(ctx, m.ID.ValueString())
	} else {
		var rows []datadack.NATGateway
		if rows, err = d.Client.NATGateways.List(ctx, ""); err == nil {
			v, err = fw.One(rows, "NAT gateway", m.Name.ValueString(), func(v datadack.NATGateway) (string, string) { return v.Name, v.ID })
		}
	}
	if err != nil {
		fw.AddError(&resp.Diagnostics, "find the NAT gateway", err)
		return
	}
	m = natGatewayFields{types.StringValue(v.ID), types.StringValue(v.Name), types.StringValue(v.VPCID), types.StringValue(v.SubnetID), types.StringValue(v.Connectivity), fw.OptionalString(v.PublicIP)}
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}
