package vpc

import (
	"context"

	datadack "github.com/DataDack/datadack-go"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	fw "github.com/DataDack/terraform-provider-datadack/internal/framework"
)

type aclResource struct{ fw.WithClient }

// NewNetworkACL is the datadack_network_acl resource.
func NewNetworkACL() resource.Resource { return &aclResource{} }

var _ fw.Resource = (*aclResource)(nil)

func (*aclResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_network_acl"
}

func (*aclResource) Updatable() []string { return []string{"name"} }

func (r *aclResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var m aclModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	v, err := r.Client.NetworkACLs.Get(ctx, m.ID.ValueString())
	if datadack.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		fw.AddError(&resp.Diagnostics, "read the network ACL", err)
		return
	}
	m.from(v)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *aclResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var m aclModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.Client.NetworkACLs.Delete(ctx, m.ID.ValueString()); err != nil {
		fw.AddError(&resp.Diagnostics, "delete the network ACL", err)
	}
}

func (*aclResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

type aclModel struct {
	ID    types.String `tfsdk:"id"`
	Name  types.String `tfsdk:"name"`
	VPCID types.String `tfsdk:"vpc_id"`
}

func (m *aclModel) from(v *datadack.NetworkACL) {
	m.ID, m.Name, m.VPCID = types.StringValue(v.ID), types.StringValue(v.Name), types.StringValue(v.VPCID)
}

func (*aclResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "A firewall for whole subnets. It is checked before the security groups of the VMs in them, and traffic needs to be allowed by both.\n\n" +
			"A network ACL **denies everything that no rule allows**, so give it its `datadack_network_acl_rule`s before you put it on a subnet with " +
			"`datadack_network_acl_association`. Answers to allowed traffic pass without a rule of their own.",
		Attributes: map[string]schema.Attribute{
			"id":     fw.ID(),
			"name":   fw.RequiredName("network ACL"),
			"vpc_id": fw.Fixed("The VPC whose subnets it can guard."),
		},
	}
}

func (r *aclResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var m aclModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	v, err := r.Client.NetworkACLs.Create(ctx, datadack.NetworkACLCreate{Name: m.Name.ValueString(), VPCID: m.VPCID.ValueString()})
	if err != nil {
		fw.AddError(&resp.Diagnostics, "create the network ACL", err)
		return
	}
	m.from(v)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *aclResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var m aclModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	v, err := r.Client.NetworkACLs.Rename(ctx, m.ID.ValueString(), m.Name.ValueString())
	if err != nil {
		fw.AddError(&resp.Diagnostics, "rename the network ACL", err)
		return
	}
	m.from(v)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}
