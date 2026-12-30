// Package vpc holds networks: VPCs, subnets and availability zones.
package vpc

import (
	"context"

	datadack "github.com/DataDack/datadack-go"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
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
	EnableACLs      types.Bool     `tfsdk:"enable_network_acls"`
	ResourceGroupID types.String   `tfsdk:"resource_group_id"`
	Timeouts        timeouts.Value `tfsdk:"timeouts"`
}

func (m *vpcModel) from(v *datadack.VPC) {
	m.ID = types.StringValue(v.ID)
	m.Name = types.StringValue(v.Name)
	m.CIDR = types.StringValue(v.CIDR)
	m.Region = types.StringValue(v.Region)
	m.EnableDNS = types.BoolValue(v.EnableDNS)
	m.EnableACLs = types.BoolValue(v.NetworkACLs)
	m.ResourceGroupID = fw.OptionalString(v.ResourceGroupID)
}

func (*vpcResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_vpc"
}

func (*vpcResource) Updatable() []string {
	return []string{"name", "enable_dns", "enable_network_acls", "resource_group_id", "timeouts"}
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
			"enable_network_acls": schema.BoolAttribute{
				MarkdownDescription: "Whether `datadack_network_acl` can guard the VPC's subnets. Off in a new VPC. Security groups are then checked at each VM only, " +
					"so a VM without a security group would be open to everything. DataDack refuses to turn this on while there is one.",
				Optional: true, Computed: true,
				PlanModifiers: []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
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
	dns, acls := m.EnableDNS.ValueBool(), m.EnableACLs.ValueBool()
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
	if acls {
		if err := r.Client.VPCs.SetNetworkACLs(ctx, v.ID, true); err != nil {
			fw.AddError(&resp.Diagnostics, "turn on the VPC's network ACLs", err)
			return
		}
		v.NetworkACLs = true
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
	acls := m.EnableACLs
	v, err := r.Client.VPCs.Update(ctx, m.ID.ValueString(), in)
	if err != nil {
		fw.AddError(&resp.Diagnostics, "update the VPC", err)
		return
	}
	m.from(v)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
	if !acls.IsUnknown() && acls.ValueBool() != v.NetworkACLs {
		if err := r.Client.VPCs.SetNetworkACLs(ctx, v.ID, acls.ValueBool()); err != nil {
			fw.AddError(&resp.Diagnostics, "change the VPC's network ACLs", err)
			return
		}
		m.EnableACLs = acls
		resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
	}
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
	if !fw.Empty(ctx, &resp.Diagnostics, "VPC", id, r.Client.VPCs.Contents) {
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

func (*vpcResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
