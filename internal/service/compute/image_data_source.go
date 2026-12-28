package compute

import (
	"context"
	"fmt"
	"strings"

	datadack "github.com/DataDack/datadack-go"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	fw "github.com/DataDack/terraform-provider-datadack/internal/framework"
)

type imageData struct{ fw.DataWithClient }

// NewImageData is the datadack_image data source.
func NewImageData() datasource.DataSource { return &imageData{} }

type imageModel struct {
	ID           types.String `tfsdk:"id"`
	OS           types.String `tfsdk:"os"`
	Version      types.String `tfsdk:"version"`
	Architecture types.String `tfsdk:"architecture"`
	Name         types.String `tfsdk:"name"`
}

func (*imageData) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_image"
}

func (*imageData) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Finds the operating system image for a VM.",
		Attributes: map[string]schema.Attribute{
			"os":           schema.StringAttribute{MarkdownDescription: "The operating system, such as `ubuntu`.", Required: true},
			"version":      schema.StringAttribute{MarkdownDescription: "Its version, such as `24.04`.", Required: true},
			"architecture": schema.StringAttribute{MarkdownDescription: "`x86_64` (the default) or `arm64`.", Optional: true, Computed: true},
			"id":           fw.Found("The image's id, for `image_id` of a VM."),
			"name":         fw.Found("The image's full name."),
		},
	}
}

func (d *imageData) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var m imageModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if m.Architecture.IsNull() {
		m.Architecture = types.StringValue("x86_64")
	}
	rows, err := d.Client.Catalog.Images(ctx)
	if err != nil {
		fw.AddError(&resp.Diagnostics, "list the images", err)
		return
	}
	var have []string
	for _, i := range rows {
		if i.OS == m.OS.ValueString() && i.Version == m.Version.ValueString() && i.Architecture == m.Architecture.ValueString() {
			m.ID, m.Name = types.StringValue(i.ID), types.StringValue(i.Name)
			resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
			return
		}
		have = append(have, describe(i))
	}
	resp.Diagnostics.AddError("There is no such image", fmt.Sprintf("DataDack has no image %s %s for %s. It has: %s",
		m.OS.ValueString(), m.Version.ValueString(), m.Architecture.ValueString(), strings.Join(have, ", ")))
}

func describe(i datadack.Image) string { return i.OS + " " + i.Version + " (" + i.Architecture + ")" }
