package vpc

import (
	"context"

	datadack "github.com/DataDack/datadack-go"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	fw "github.com/DataDack/terraform-provider-datadack/internal/framework"
)

type aclAssociationResource struct{ fw.WithClient }

// NewNetworkACLAssociation is the datadack_network_acl_association resource.
func NewNetworkACLAssociation() resource.Resource { return &aclAssociationResource{} }

var _ fw.Resource = (*aclAssociationResource)(nil)

type aclAssociationModel struct {
	ID       types.String `tfsdk:"id"`
	ACLID    types.String `tfsdk:"network_acl_id"`
	SubnetID types.String `tfsdk:"subnet_id"`
}

func (*aclAssociationResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_network_acl_association"
}

func (*aclAssociationResource) Updatable() []string { return nil }

func (*aclAssociationResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Puts a `datadack_network_acl` on a subnet. A subnet has at most one, and its VPC needs `enable_network_acls = true`.\n\n" +
			"~> **The rules count from this moment.** Name the rules in `depends_on`, as in the example, so that the subnet is not cut off before they are there.",
		Attributes: map[string]schema.Attribute{
			"id":             fw.Computed("The subnet's id."),
			"network_acl_id": fw.Fixed("The network ACL."),
			"subnet_id":      fw.Fixed("The subnet, in the ACL's VPC."),
		},
	}
}

func (r *aclAssociationResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var m aclAssociationModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.Client.NetworkACLs.Associate(ctx, m.ACLID.ValueString(), m.SubnetID.ValueString()); err != nil {
		fw.AddError(&resp.Diagnostics, "put the network ACL on the subnet", err)
		return
	}
	m.ID = m.SubnetID
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *aclAssociationResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var m aclAssociationModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	on, err := r.Client.NetworkACLs.Associated(ctx, m.ACLID.ValueString(), m.SubnetID.ValueString())
	if err != nil && !datadack.IsNotFound(err) {
		fw.AddError(&resp.Diagnostics, "read the network ACL's subnets", err)
		return
	}
	if !on {
		resp.State.RemoveResource(ctx)
		return
	}
	m.ID = m.SubnetID
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *aclAssociationResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var m aclAssociationModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.Client.NetworkACLs.Disassociate(ctx, m.ACLID.ValueString(), m.SubnetID.ValueString()); err != nil {
		fw.AddError(&resp.Diagnostics, "take the network ACL off the subnet", err)
	}
}

func (*aclAssociationResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	fw.ImportParts(ctx, req, resp, "network_acl_id", "subnet_id")
}

// Update is never called: every field replaces the association.
func (*aclAssociationResource) Update(context.Context, resource.UpdateRequest, *resource.UpdateResponse) {
}
