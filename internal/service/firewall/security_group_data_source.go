package firewall

import (
	"context"

	datadack "github.com/DataDack/datadack-go"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"

	fw "github.com/DataDack/terraform-provider-datadack/internal/framework"
)

type groupData struct{ fw.DataWithClient }

// NewSecurityGroupData is the datadack_security_group data source.
func NewSecurityGroupData() datasource.DataSource { return &groupData{} }

func (*groupData) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_security_group"
}

func (*groupData) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Finds a security group by id or by name.",
		Attributes: map[string]schema.Attribute{
			"id":          fw.LookupID("security group"),
			"name":        fw.LookupName("security group"),
			"description": fw.Found("What the group is for."),
			"vpc_id": schema.StringAttribute{
				MarkdownDescription: "The VPC the group is for. Set it to look for a name in that VPC only.",
				Optional:            true, Computed: true,
			},
		},
	}
}

func (d *groupData) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var m groupModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var v *datadack.SecurityGroup
	var err error
	if m.Name.IsNull() {
		v, err = d.Client.SecurityGroups.Get(ctx, m.ID.ValueString())
	} else {
		var rows []datadack.SecurityGroup
		if rows, err = d.Client.SecurityGroups.List(ctx, m.VPCID.ValueString()); err == nil {
			v, err = fw.One(rows, "security group", m.Name.ValueString(), func(v datadack.SecurityGroup) (string, string) { return v.Name, v.ID })
		}
	}
	if err != nil {
		fw.AddError(&resp.Diagnostics, "find the security group", err)
		return
	}
	m.from(v)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}
