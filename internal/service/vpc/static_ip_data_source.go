package vpc

import (
	"context"

	datadack "github.com/DataDack/datadack-go"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"

	fw "github.com/DataDack/terraform-provider-datadack/internal/framework"
)

type staticIPData struct{ fw.DataWithClient }

// NewStaticIPData is the datadack_static_ip data source.
func NewStaticIPData() datasource.DataSource { return &staticIPData{} }

func (*staticIPData) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_static_ip"
}

func (*staticIPData) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Finds a static IP by id or by name.",
		Attributes: map[string]schema.Attribute{
			"id":         fw.LookupID("static IP"),
			"name":       fw.LookupName("static IP"),
			"region":     fw.Found("The region's code."),
			"ip_address": fw.Found("The address."),
		},
	}
}

func (d *staticIPData) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var m staticIPFields
	resp.Diagnostics.Append(req.Config.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var v *datadack.StaticIP
	var err error
	if m.Name.IsNull() {
		v, err = d.Client.StaticIPs.Get(ctx, m.ID.ValueString())
	} else {
		var rows []datadack.StaticIP
		if rows, err = d.Client.StaticIPs.List(ctx); err == nil {
			v, err = fw.One(rows, "static IP", m.Name.ValueString(), func(v datadack.StaticIP) (string, string) { return v.Name, v.ID })
		}
	}
	if err != nil {
		fw.AddError(&resp.Diagnostics, "find the static IP", err)
		return
	}
	m.from(v)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}
