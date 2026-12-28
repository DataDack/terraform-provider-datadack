package vpc

import (
	"context"

	datadack "github.com/DataDack/datadack-go"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	fw "github.com/DataDack/terraform-provider-datadack/internal/framework"
)

type vpcData struct{ fw.DataWithClient }

// NewVPCData is the datadack_vpc data source.
func NewVPCData() datasource.DataSource { return &vpcData{} }

type vpcDataModel struct {
	ID              types.String `tfsdk:"id"`
	Name            types.String `tfsdk:"name"`
	CIDR            types.String `tfsdk:"cidr"`
	Region          types.String `tfsdk:"region"`
	EnableDNS       types.Bool   `tfsdk:"enable_dns"`
	ResourceGroupID types.String `tfsdk:"resource_group_id"`
}

func (*vpcData) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_vpc"
}

func (*vpcData) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Finds a VPC by id or by name.",
		Attributes: map[string]schema.Attribute{
			"id":                fw.LookupID("VPC"),
			"name":              fw.LookupName("VPC"),
			"cidr":              fw.Found("The VPC's IPv4 range."),
			"region":            fw.Found("The region's code."),
			"enable_dns":        schema.BoolAttribute{MarkdownDescription: "Whether DNS is on in the VPC.", Computed: true},
			"resource_group_id": fw.Found("The resource group the VPC belongs to."),
		},
	}
}

func (d *vpcData) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var m vpcDataModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var v *datadack.VPC
	var err error
	if m.Name.IsNull() {
		v, err = d.Client.VPCs.Get(ctx, m.ID.ValueString())
	} else {
		var rows []datadack.VPC
		if rows, err = d.Client.VPCs.List(ctx); err == nil {
			v, err = fw.One(rows, "VPC", m.Name.ValueString(), func(v datadack.VPC) (string, string) { return v.Name, v.ID })
		}
	}
	if err != nil {
		fw.AddError(&resp.Diagnostics, "find the VPC", err)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &vpcDataModel{
		ID: types.StringValue(v.ID), Name: types.StringValue(v.Name), CIDR: types.StringValue(v.CIDR), Region: types.StringValue(v.Region),
		EnableDNS: types.BoolValue(v.EnableDNS), ResourceGroupID: fw.OptionalString(v.ResourceGroupID),
	})...)
}
