package loadbalancer

import (
	"context"

	datadack "github.com/DataDack/datadack-go"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"

	fw "github.com/DataDack/terraform-provider-datadack/internal/framework"
)

type targetGroupData struct{ fw.DataWithClient }

// NewTargetGroupData is the datadack_target_group data source.
func NewTargetGroupData() datasource.DataSource { return &targetGroupData{} }

func (*targetGroupData) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_target_group"
}

func (*targetGroupData) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	number := func(d string) schema.Int64Attribute {
		return schema.Int64Attribute{MarkdownDescription: d, Computed: true}
	}
	resp.Schema = schema.Schema{
		MarkdownDescription: "Finds a target group by id or by name.",
		Attributes: map[string]schema.Attribute{
			"id":                            fw.LookupID("target group"),
			"name":                          fw.LookupName("target group"),
			"vpc_id":                        fw.Found("The VPC the targets are in."),
			"protocol":                      fw.Found("`HTTP` or `TCP`."),
			"port":                          number("The port the targets listen on."),
			"algorithm":                     fw.Found("`round_robin`, `least_connections` or `ip_hash`."),
			"health_check_path":             fw.Found("The path that is asked for to see whether a target works."),
			"health_check_interval_seconds": number("How often each target is checked."),
			"healthy_threshold":             number("How many good checks in a row bring a target back."),
			"unhealthy_threshold":           number("How many failed checks in a row take a target out."),
			"proxy_protocol":                schema.BoolAttribute{MarkdownDescription: "Whether the targets are told each client's address with the PROXY protocol.", Computed: true},
		},
	}
}

func (d *targetGroupData) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var m targetGroupModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var g *datadack.TargetGroup
	var err error
	if m.Name.IsNull() {
		g, err = d.Client.TargetGroups.Get(ctx, m.ID.ValueString())
	} else {
		var rows []datadack.TargetGroup
		if rows, err = d.Client.TargetGroups.List(ctx); err == nil {
			g, err = fw.One(rows, "target group", m.Name.ValueString(), func(g datadack.TargetGroup) (string, string) { return g.Name, g.ID })
		}
	}
	if err != nil {
		fw.AddError(&resp.Diagnostics, "find the target group", err)
		return
	}
	m.from(g)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}
