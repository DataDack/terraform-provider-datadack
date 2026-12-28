package vpc

import (
	"context"

	datadack "github.com/DataDack/datadack-go"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	fw "github.com/DataDack/terraform-provider-datadack/internal/framework"
)

type subnetData struct{ fw.DataWithClient }

// NewSubnetData is the datadack_subnet data source.
func NewSubnetData() datasource.DataSource { return &subnetData{} }

type subnetDataModel struct {
	ID               types.String `tfsdk:"id"`
	Name             types.String `tfsdk:"name"`
	VPCID            types.String `tfsdk:"vpc_id"`
	CIDR             types.String `tfsdk:"cidr"`
	AvailabilityZone types.String `tfsdk:"availability_zone"`
	IsPublic         types.Bool   `tfsdk:"is_public"`
	Region           types.String `tfsdk:"region"`
	GatewayIP        types.String `tfsdk:"gateway_ip"`
}

func (*subnetData) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_subnet"
}

func (*subnetData) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Finds a subnet by id or by name.",
		Attributes: map[string]schema.Attribute{
			"id":   fw.LookupID("subnet"),
			"name": fw.LookupName("subnet"),
			"vpc_id": schema.StringAttribute{
				MarkdownDescription: "The VPC the subnet is in. Set it to look for a name in that VPC only.",
				Optional:            true, Computed: true,
			},
			"cidr":              fw.Found("The subnet's IPv4 range."),
			"availability_zone": fw.Found("The zone's code."),
			"is_public":         schema.BoolAttribute{MarkdownDescription: "Whether the subnet is public.", Computed: true},
			"region":            fw.Found("The region's code."),
			"gateway_ip":        fw.Found("The address of the subnet's gateway."),
		},
	}
}

func (d *subnetData) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var m subnetDataModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var v *datadack.Subnet
	var err error
	if m.Name.IsNull() {
		v, err = d.Client.Subnets.Get(ctx, m.ID.ValueString())
	} else {
		var rows []datadack.Subnet
		if rows, err = d.Client.Subnets.List(ctx, m.VPCID.ValueString()); err == nil {
			v, err = fw.One(rows, "subnet", m.Name.ValueString(), func(v datadack.Subnet) (string, string) { return v.Name, v.ID })
		}
	}
	var full subnetModel
	if err == nil {
		err = full.from(ctx, d.Client, v)
	}
	if err != nil {
		fw.AddError(&resp.Diagnostics, "find the subnet", err)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &subnetDataModel{
		ID: full.ID, Name: full.Name, VPCID: full.VPCID, CIDR: full.CIDR, AvailabilityZone: full.AvailabilityZone,
		IsPublic: full.IsPublic, Region: full.Region, GatewayIP: full.GatewayIP,
	})...)
}
