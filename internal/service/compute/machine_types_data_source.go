package compute

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	fw "github.com/DataDack/terraform-provider-datadack/internal/framework"
)

type machineTypesData struct{ fw.DataWithClient }

// NewMachineTypesData is the datadack_machine_types data source.
func NewMachineTypesData() datasource.DataSource { return &machineTypesData{} }

type machineTypesModel struct {
	MachineTypes []machineTypeModel `tfsdk:"machine_types"`
}

type machineTypeModel struct {
	Name         types.String  `tfsdk:"name"`
	Family       types.String  `tfsdk:"family"`
	Architecture types.String  `tfsdk:"architecture"`
	VCPUs        types.Int64   `tfsdk:"vcpus"`
	MemoryGB     types.Float64 `tfsdk:"memory_gb"`
	GPUs         types.Int64   `tfsdk:"gpus"`
	MonthlyPrice types.Float64 `tfsdk:"monthly_price"`
}

func (*machineTypesData) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_machine_types"
}

func (*machineTypesData) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	number := func(description string) schema.Int64Attribute {
		return schema.Int64Attribute{MarkdownDescription: description, Computed: true}
	}
	decimal := func(description string) schema.Float64Attribute {
		return schema.Float64Attribute{MarkdownDescription: description, Computed: true}
	}
	resp.Schema = schema.Schema{
		MarkdownDescription: "Lists the machine types that a VM can have.",
		Attributes: map[string]schema.Attribute{
			"machine_types": schema.ListNestedAttribute{
				MarkdownDescription: "The machine types, by name.",
				Computed:            true,
				NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{
					"name":          fw.Found("The name, for `machine_type` of a VM."),
					"family":        fw.Found("The family, such as `compute`."),
					"architecture":  fw.Found("The processor's architecture."),
					"vcpus":         number("The number of virtual CPUs."),
					"memory_gb":     decimal("The memory in GB."),
					"gpus":          number("The number of GPUs."),
					"monthly_price": decimal("The price in rupees for a month, before tax and discounts."),
				}},
			},
		},
	}
}

func (d *machineTypesData) Read(ctx context.Context, _ datasource.ReadRequest, resp *datasource.ReadResponse) {
	rows, err := d.Client.Catalog.MachineTypes(ctx)
	if err != nil {
		fw.AddError(&resp.Diagnostics, "list the machine types", err)
		return
	}
	m := machineTypesModel{MachineTypes: []machineTypeModel{}}
	for _, t := range rows {
		m.MachineTypes = append(m.MachineTypes, machineTypeModel{
			Name: types.StringValue(t.Name), Family: types.StringValue(t.Family), Architecture: types.StringValue(t.Architecture),
			VCPUs: types.Int64Value(int64(t.VCPUs)), MemoryGB: types.Float64Value(t.MemoryGB), GPUs: types.Int64Value(int64(t.GPUs)),
			MonthlyPrice: types.Float64Value(t.MonthlyPrice),
		})
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}
