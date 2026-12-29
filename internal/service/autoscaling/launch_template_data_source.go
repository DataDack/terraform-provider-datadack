package autoscaling

import (
	"context"

	datadack "github.com/DataDack/datadack-go"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	fw "github.com/DataDack/terraform-provider-datadack/internal/framework"
)

type templateData struct{ fw.DataWithClient }

// NewLaunchTemplateData is the datadack_launch_template data source.
func NewLaunchTemplateData() datasource.DataSource { return &templateData{} }

func (*templateData) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_launch_template"
}

func (*templateData) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Finds a launch template by id or by name, and shows its default version.",
		Attributes: map[string]schema.Attribute{
			"id":                 fw.LookupID("launch template"),
			"name":               fw.LookupName("launch template"),
			"description":        fw.Found("What the template is for."),
			"region":             fw.Found("The region's code."),
			"machine_type":       fw.Found("The machine type's name. Empty when it is left to the groups."),
			"image_id":           fw.Found("The operating system image."),
			"ssh_key_id":         fw.Found("The SSH key that can sign in to the VMs."),
			"security_group_ids": schema.SetAttribute{MarkdownDescription: "The security groups of the VMs.", ElementType: types.StringType, Computed: true},
			"user_data":          fw.Found("What runs at a VM's first start."),
			"boot_disk_gb":       schema.Int64Attribute{MarkdownDescription: "The boot disk's size in GB.", Computed: true},
			"data_disks": schema.ListNestedAttribute{MarkdownDescription: "Extra disks that every VM is launched with.", Computed: true,
				NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{
					"size_gb":        schema.Int64Attribute{MarkdownDescription: "The size in GB.", Computed: true},
					"delete_with_vm": schema.BoolAttribute{MarkdownDescription: "Whether the disk goes when its VM does.", Computed: true},
				}}},
			"public_ip_type": fw.Found("The kind of public address each VM gets: `none`, `dynamic` or `static`."),
			"billing_cycle":  fw.Found("How the VMs are billed: `hourly` or `monthly`."),
			"version":        schema.Int64Attribute{MarkdownDescription: "The default version's number.", Computed: true},
		},
	}
}

func (d *templateData) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var m templateModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var t *datadack.LaunchTemplate
	var err error
	if m.Name.IsNull() {
		t, err = d.Client.LaunchTemplates.Default(ctx, m.ID.ValueString())
	} else {
		var rows, defaults []datadack.LaunchTemplate
		rows, err = d.Client.LaunchTemplates.List(ctx)
		for _, r := range rows {
			if r.Version == r.DefaultVersion {
				defaults = append(defaults, r)
			}
		}
		if err == nil {
			t, err = fw.One(defaults, "launch template", m.Name.ValueString(), func(t datadack.LaunchTemplate) (string, string) { return t.Name, t.ID })
		}
	}
	if err == nil {
		err = m.from(ctx, d.Client, t)
	}
	if err != nil {
		fw.AddError(&resp.Diagnostics, "find the launch template", err)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}
