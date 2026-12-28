package storage

import (
	"context"

	datadack "github.com/DataDack/datadack-go"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"

	fw "github.com/DataDack/terraform-provider-datadack/internal/framework"
)

type diskData struct{ fw.DataWithClient }

// NewDiskData is the datadack_disk data source.
func NewDiskData() datasource.DataSource { return &diskData{} }

func (*diskData) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_disk"
}

func (*diskData) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Finds a disk by id or by name.",
		Attributes: map[string]schema.Attribute{
			"id":                fw.LookupID("disk"),
			"name":              fw.LookupName("disk"),
			"description":       fw.Found("What the disk is for."),
			"size_gb":           schema.Int64Attribute{MarkdownDescription: "The size in GB.", Computed: true},
			"availability_zone": fw.Found("The zone's code."),
			"region":            fw.Found("The region's code."),
		},
	}
}

func (d *diskData) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var m diskFields
	resp.Diagnostics.Append(req.Config.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var v *datadack.Disk
	var err error
	if m.Name.IsNull() {
		v, err = d.Client.Disks.Get(ctx, m.ID.ValueString())
	} else {
		var rows []datadack.Disk
		if rows, err = d.Client.Disks.List(ctx, ""); err == nil {
			v, err = fw.One(rows, "disk", m.Name.ValueString(), func(v datadack.Disk) (string, string) { return v.Name, v.ID })
		}
	}
	if err != nil {
		fw.AddError(&resp.Diagnostics, "find the disk", err)
		return
	}
	m.from(v)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}
