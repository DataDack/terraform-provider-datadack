// Package vpc holds networks: VPCs, subnets and availability zones.
package vpc

import (
	"context"

	datadack "github.com/DataDack/datadack-go"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	fw "github.com/DataDack/terraform-provider-datadack/internal/framework"
)

type vpcResource struct{ fw.WithClient }

// NewVPC is the datadack_vpc resource.
func NewVPC() resource.Resource { return &vpcResource{} }

var _ fw.Resource = (*vpcResource)(nil)

type vpcModel struct {
	ID              types.String   `tfsdk:"id"`
	Name            types.String   `tfsdk:"name"`
	CIDR            types.String   `tfsdk:"cidr"`
	Region          types.String   `tfsdk:"region"`
	EnableDNS       types.Bool     `tfsdk:"enable_dns"`
	ResourceGroupID types.String   `tfsdk:"resource_group_id"`
	Timeouts        timeouts.Value `tfsdk:"timeouts"`
}

func (m *vpcModel) from(v *datadack.VPC) {
	m.ID = types.StringValue(v.ID)
	m.Name = types.StringValue(v.Name)
	m.CIDR = types.StringValue(v.CIDR)
	m.Region = types.StringValue(v.Region)
	m.EnableDNS = types.BoolValue(v.EnableDNS)
	m.ResourceGroupID = fw.OptionalString(v.ResourceGroupID)
}

func (*vpcResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_vpc"
}

func (*vpcResource) Updatable() []string {
	return []string{"name", "enable_dns", "resource_group_id", "timeouts"}
}

func (*vpcResource) Schema(ctx context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "A private network in one region.\n\n" +
			"DataDack gives every VPC a router, a main route table and a default security group. They are not part of the Terraform state.\n\n" +
			"Deleting a VPC in DataDack also deletes what is inside it. To keep Terraform from removing things it did not make, " +
			"`terraform destroy` stops when the VPC still holds anything else, and lists it.",
		Attributes: map[string]schema.Attribute{
			"id":     fw.ID(),
			"name":   fw.Name("VPC"),
			"cidr":   fw.Fixed("The VPC's IPv4 range, such as `10.0.0.0/16`. Subnets take their ranges from it.", fw.IPv4CIDR()),
			"region": fw.Fixed("The region's code, such as `ap-south-3`."),
			"enable_dns": schema.BoolAttribute{
				MarkdownDescription: "Whether DNS is on in the VPC. On by default.",
				Optional:            true, Computed: true,
				Default: booldefault.StaticBool(true),
			},
			"resource_group_id": schema.StringAttribute{
				MarkdownDescription: "The resource group the VPC belongs to. The account's default group when left out.",
				Optional:            true, Computed: true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"timeouts": fw.Timeouts(ctx),
		},
	}
}

func (r *vpcResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var m vpcModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := fw.Limit(ctx, &resp.Diagnostics, fw.CreateTimeout, m.Timeouts.Create)
	defer cancel()
	dns := m.EnableDNS.ValueBool()
	v, err := r.Client.VPCs.Create(ctx, datadack.VPCCreate{
		Name: m.Name.ValueString(), CIDR: m.CIDR.ValueString(), Region: m.Region.ValueString(),
		ResourceGroupID: m.ResourceGroupID.ValueString(),
	})
	if err != nil {
		fw.AddError(&resp.Diagnostics, "create the VPC", err)
		return
	}
	// From here on the VPC exists, so it goes into the state whatever happens
	// next.
	save := func(v *datadack.VPC) {
		m.from(v)
		resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
	}
	save(v)
	if v, err = r.Client.VPCs.WaitAvailable(ctx, v.ID); err != nil {
		fw.AddError(&resp.Diagnostics, "create the VPC", err)
		return
	}
	if v.EnableDNS != dns { // the API sets it only on a VPC that exists
		if v, err = r.Client.VPCs.Update(ctx, v.ID, datadack.VPCUpdate{EnableDNS: &dns}); err != nil {
			fw.AddError(&resp.Diagnostics, "set the VPC's DNS", err)
			return
		}
	}
	save(v)
}

func (r *vpcResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var m vpcModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	v, err := r.Client.VPCs.Get(ctx, m.ID.ValueString())
	if datadack.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		fw.AddError(&resp.Diagnostics, "read the VPC", err)
		return
	}
	m.from(v)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *vpcResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var m, old vpcModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &old)...)
	if resp.Diagnostics.HasError() {
		return
	}
	in := datadack.VPCUpdate{Name: m.Name.ValueString(), EnableDNS: m.EnableDNS.ValueBoolPointer()}
	if fw.Changed(m.ResourceGroupID, old.ResourceGroupID) {
		in.ResourceGroupID = m.ResourceGroupID.ValueStringPointer()
	}
	v, err := r.Client.VPCs.Update(ctx, m.ID.ValueString(), in)
	if err != nil {
		fw.AddError(&resp.Diagnostics, "update the VPC", err)
		return
	}
	m.from(v)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *vpcResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var m vpcModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := fw.Limit(ctx, &resp.Diagnostics, fw.DeleteTimeout, m.Timeouts.Delete)
	defer cancel()
	id := m.ID.ValueString()
	if !empty(ctx, &resp.Diagnostics, "VPC", id, r.Client.VPCs.Contents) {
		return
	}
	err := r.Client.VPCs.Delete(ctx, id)
	if err == nil {
		err = r.Client.VPCs.WaitGone(ctx, id)
	}
	if err != nil {
		fw.AddError(&resp.Diagnostics, "delete the VPC", err)
	}
}

// empty reports whether a network can be deleted without taking anything else
// with it, and explains when it cannot.
func empty(ctx context.Context, diags *diag.Diagnostics, what, id string, contents func(context.Context, string) ([]datadack.Content, error)) bool {
	rows, err := contents(ctx, id)
	if datadack.IsNotFound(err) {
		return true
	}
	if err != nil {
		fw.AddError(diags, "check what the "+what+" still holds", err)
		return false
	}
	if len(rows) > 0 {
		diags.AddError("The "+what+" is not empty",
			"DataDack would delete these together with the "+what+", or refuse because of them:\n"+fw.List(rows)+
				"\n\nTerraform did not make them for this "+what+", or does not know that they belong to it. "+
				"Delete them first, or bring them in with terraform import.")
	}
	return len(rows) == 0
}

func (*vpcResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
