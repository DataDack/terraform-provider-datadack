package autoscaling

import (
	"context"

	datadack "github.com/DataDack/datadack-go"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	fw "github.com/DataDack/terraform-provider-datadack/internal/framework"
)

type groupData struct{ fw.DataWithClient }

// NewGroupData is the datadack_autoscaling_group data source.
func NewGroupData() datasource.DataSource { return &groupData{} }

type groupDataModel struct {
	groupFields
	VMs []groupVM `tfsdk:"vms"`
}

type groupVM struct {
	ID        types.String `tfsdk:"id"`
	Name      types.String `tfsdk:"name"`
	PrivateIP types.String `tfsdk:"private_ip"`
	PublicIP  types.String `tfsdk:"public_ip"`
	Zone      types.String `tfsdk:"availability_zone"`
	InService types.Bool   `tfsdk:"in_service"`
}

func (*groupData) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_autoscaling_group"
}

func (*groupData) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	number := func(d string) schema.Int64Attribute {
		return schema.Int64Attribute{MarkdownDescription: d, Computed: true}
	}
	resp.Schema = schema.Schema{
		MarkdownDescription: "Finds an auto scaling group by id or by name, with the VMs it has now.",
		Attributes: map[string]schema.Attribute{
			"id":                         fw.LookupID("auto scaling group"),
			"name":                       fw.LookupName("auto scaling group"),
			"description":                fw.Found("What the group is for."),
			"min_size":                   number("The fewest VMs the group has."),
			"max_size":                   number("The most VMs the group has."),
			"desired_size":               number("How many VMs the group should have now."),
			"launch_template_id":         fw.Found("The launch template of new VMs."),
			"launch_template_version":    number("The template's version. Empty for its default version."),
			"subnet_ids":                 schema.SetAttribute{MarkdownDescription: "The subnets the VMs are in.", ElementType: types.StringType, Computed: true},
			"machine_types":              schema.ListAttribute{MarkdownDescription: "The machine types used instead of the template's.", ElementType: types.StringType, Computed: true},
			"target_group_ids":           schema.SetAttribute{MarkdownDescription: "The target groups that the VMs are added to.", ElementType: types.StringType, Computed: true},
			"health_check_type":          fw.Found("`instance` or `load_balancer`."),
			"health_check_grace_seconds": number("How long a new VM has before its health counts."),
			"cooldown_seconds":           number("How long the group waits between two changes of its size."),
			"max_vm_lifetime_seconds":    number("The age at which VMs are replaced. Empty for no limit."),
			"termination_policies":       schema.ListAttribute{MarkdownDescription: "Which VM goes first when the group shrinks.", ElementType: types.StringType, Computed: true},
			"zone_balance":               fw.Found("`balanced_best_effort` or `balanced_only`."),
			"region":                     fw.Found("The region's code."),
			"vms": schema.ListNestedAttribute{MarkdownDescription: "The VMs of the group now.", Computed: true, NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{
				"id":                fw.Found("The VM's id."),
				"name":              fw.Found("The VM's name."),
				"private_ip":        fw.Found("The VM's address in the subnet."),
				"public_ip":         fw.Found("The VM's public address. Empty when it has none."),
				"availability_zone": fw.Found("The zone's code."),
				"in_service":        schema.BoolAttribute{MarkdownDescription: "Whether the VM counts as a working one.", Computed: true},
			}}},
		},
	}
}

func (d *groupData) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var m groupDataModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	fail := func(err error) { fw.AddError(&resp.Diagnostics, "find the auto scaling group", err) }
	id := m.ID.ValueString()
	if !m.Name.IsNull() {
		rows, err := d.Client.AutoScaling.List(ctx)
		var g *datadack.AutoScalingGroup
		if err == nil {
			g, err = fw.One(rows, "auto scaling group", m.Name.ValueString(), func(g datadack.AutoScalingGroup) (string, string) { return g.Name, g.ID })
		}
		if err != nil {
			fail(err)
			return
		}
		id = g.ID
	}
	g, err := d.Client.AutoScaling.Get(ctx, id) // a listing has no subnets
	var vms []datadack.GroupVM
	if err == nil {
		vms, err = d.Client.AutoScaling.VMs(ctx, id)
	}
	if err == nil {
		err = m.from(ctx, d.Client, g)
	}
	if err != nil {
		fail(err)
		return
	}
	m.DesiredSize = types.Int64Value(int64(g.DesiredSize))
	m.VMs = []groupVM{}
	for _, v := range vms {
		m.VMs = append(m.VMs, groupVM{types.StringValue(v.VMID), types.StringValue(v.Name), types.StringValue(v.PrivateIP), types.StringValue(v.PublicIP), types.StringValue(v.Zone), types.BoolValue(v.InService())})
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}
