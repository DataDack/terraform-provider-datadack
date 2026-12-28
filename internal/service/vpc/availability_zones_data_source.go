package vpc

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	fw "github.com/DataDack/terraform-provider-datadack/internal/framework"
)

type zonesData struct{ fw.DataWithClient }

// NewZonesData is the datadack_availability_zones data source.
func NewZonesData() datasource.DataSource { return &zonesData{} }

type zonesModel struct {
	Region types.String `tfsdk:"region"`
	Codes  []string     `tfsdk:"codes"`
	Zones  []zoneModel  `tfsdk:"zones"`
}

type zoneModel struct {
	Code       types.String `tfsdk:"code"`
	Name       types.String `tfsdk:"name"`
	Region     types.String `tfsdk:"region"`
	RegionName types.String `tfsdk:"region_name"`
}

func (*zonesData) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_availability_zones"
}

func (*zonesData) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Lists the regions and their availability zones that take new resources.",
		Attributes: map[string]schema.Attribute{
			"region": schema.StringAttribute{MarkdownDescription: "Lists only this region's zones, such as `ap-south-3`.", Optional: true},
			"codes": schema.ListAttribute{MarkdownDescription: "The zones' codes, in alphabetical order.",
				ElementType: types.StringType, Computed: true},
			"zones": schema.ListNestedAttribute{
				MarkdownDescription: "The zones, in the same order.",
				Computed:            true,
				NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{
					"code":        fw.Found("The zone's code, such as `ap-south-3a`."),
					"name":        fw.Found("The zone's name."),
					"region":      fw.Found("The region's code."),
					"region_name": fw.Found("The region's name."),
				}},
			},
		},
	}
}

func (d *zonesData) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var m zonesModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	rows, err := d.Client.Zones.List(ctx)
	if err != nil {
		fw.AddError(&resp.Diagnostics, "list the availability zones", err)
		return
	}
	m.Codes, m.Zones = []string{}, []zoneModel{}
	for _, z := range rows {
		if !z.IsAvailable || !m.Region.IsNull() && z.RegionCode != m.Region.ValueString() {
			continue
		}
		m.Codes = append(m.Codes, z.Code)
		m.Zones = append(m.Zones, zoneModel{Code: types.StringValue(z.Code), Name: types.StringValue(z.Name),
			Region: types.StringValue(z.RegionCode), RegionName: types.StringValue(z.RegionName)})
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}
