package compute

import (
	"context"

	datadack "github.com/DataDack/datadack-go"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	fw "github.com/DataDack/terraform-provider-datadack/internal/framework"
)

type vmData struct{ fw.DataWithClient }

// NewVMData is the datadack_vm data source.
func NewVMData() datasource.DataSource { return &vmData{} }

func (*vmData) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_vm"
}

func (*vmData) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Finds a VM by id or by name.",
		Attributes: map[string]schema.Attribute{
			"id":                     fw.LookupID("VM"),
			"name":                   fw.LookupName("VM"),
			"description":            fw.Found("What the VM is for."),
			"machine_type":           fw.Found("The machine type's name."),
			"image_id":               fw.Found("The operating system image."),
			"subnet_id":              fw.Found("The subnet the VM is in."),
			"availability_zone":      fw.Found("The zone's code."),
			"security_group_ids":     schema.SetAttribute{MarkdownDescription: "The security groups of the VM.", ElementType: types.StringType, Computed: true},
			"ssh_key_id":             fw.Found("The SSH key the VM was created with."),
			"user_data":              fw.Found("What ran at the first start."),
			"private_ip":             fw.Found("The VM's address in the subnet."),
			"boot_disk_gb":           schema.Int64Attribute{MarkdownDescription: "The boot disk's size in GB.", Computed: true},
			"public_ip_type":         fw.Found("The kind of the VM's own public address: `none`, `dynamic` or `static`. `none` also when it has a `datadack_static_ip`."),
			"termination_protection": schema.BoolAttribute{MarkdownDescription: "Whether DataDack refuses to delete the VM.", Computed: true},
			"resource_group_id":      fw.Found("The resource group the VM belongs to."),
			"region":                 fw.Found("The region's code."),
			"vpc_id":                 fw.Found("The VPC the subnet is in."),
			"public_ip":              fw.Found("The VM's public address. Empty when it has none."),
			"hostname":               fw.Found("The name the VM calls itself."),
		},
	}
}

func (d *vmData) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var m vmFields
	resp.Diagnostics.Append(req.Config.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var v *datadack.VM
	var err error
	if m.Name.IsNull() {
		v, err = d.Client.VMs.Get(ctx, m.ID.ValueString())
	} else {
		var rows []datadack.VM
		if rows, err = d.Client.VMs.List(ctx); err == nil {
			v, err = fw.One(rows, "VM", m.Name.ValueString(), func(v datadack.VM) (string, string) { return v.Name, v.ID })
		}
	}
	if err == nil {
		err = m.from(ctx, d.Client, v)
	}
	if err != nil {
		fw.AddError(&resp.Diagnostics, "find the VM", err)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}
