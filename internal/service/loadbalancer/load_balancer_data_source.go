package loadbalancer

import (
	"context"

	datadack "github.com/DataDack/datadack-go"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	fw "github.com/DataDack/terraform-provider-datadack/internal/framework"
)

type balancerData struct{ fw.DataWithClient }

// NewLoadBalancerData is the datadack_load_balancer data source.
func NewLoadBalancerData() datasource.DataSource { return &balancerData{} }

func (*balancerData) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_load_balancer"
}

func (*balancerData) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Finds a load balancer by id or by name.",
		Attributes: map[string]schema.Attribute{
			"id":                 fw.LookupID("load balancer"),
			"name":               fw.LookupName("load balancer"),
			"type":               fw.Found("`application` or `network`."),
			"subnet_id":          fw.Found("The first subnet it is in."),
			"extra_subnet_ids":   schema.SetAttribute{MarkdownDescription: "The other subnets it is in.", ElementType: types.StringType, Computed: true},
			"security_group_ids": schema.SetAttribute{MarkdownDescription: "The security groups that say who may reach it.", ElementType: types.StringType, Computed: true},
			"resource_group_id":  fw.Found("The resource group it belongs to."),
			"vpc_id":             fw.Found("The VPC that `subnet_id` is in."),
			"dns_name":           fw.Found("The load balancer's own host name."),
			"public_ip":          fw.Found("The load balancer's public address."),
			"private_ip":         fw.Found("Its address in `subnet_id`."),
		},
	}
}

func (d *balancerData) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var m balancerFields
	resp.Diagnostics.Append(req.Config.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var l *datadack.LoadBalancer
	var err error
	if m.Name.IsNull() {
		l, err = d.Client.LoadBalancers.Get(ctx, m.ID.ValueString())
	} else {
		var rows []datadack.LoadBalancer
		if rows, err = d.Client.LoadBalancers.List(ctx); err == nil {
			l, err = fw.One(rows, "load balancer", m.Name.ValueString(), func(l datadack.LoadBalancer) (string, string) { return l.Name, l.ID })
		}
	}
	if err == nil {
		err = m.from(ctx, d.Client, l)
	}
	if err != nil {
		fw.AddError(&resp.Diagnostics, "find the load balancer", err)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}
