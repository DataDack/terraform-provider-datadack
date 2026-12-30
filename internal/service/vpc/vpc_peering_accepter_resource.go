package vpc

import (
	"context"

	datadack "github.com/DataDack/datadack-go"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	fw "github.com/DataDack/terraform-provider-datadack/internal/framework"
)

type accepterResource struct{ fw.WithClient }

// NewVPCPeeringAccepter is the datadack_vpc_peering_accepter resource.
func NewVPCPeeringAccepter() resource.Resource { return &accepterResource{} }

var _ fw.Resource = (*accepterResource)(nil)

func (*accepterResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_vpc_peering_accepter"
}

func (*accepterResource) Updatable() []string { return nil }

func (r *accepterResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var m accepterModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	v, err := r.Client.Peerings.Get(ctx, m.ID.ValueString())
	if datadack.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		fw.AddError(&resp.Diagnostics, "read the peering", err)
		return
	}
	m.from(v)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *accepterResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var m accepterModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.Client.Peerings.Delete(ctx, m.ID.ValueString()); err != nil {
		fw.AddError(&resp.Diagnostics, "delete the peering", err)
	}
}

func (*accepterResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

// Update is never called: every field replaces the acceptance.
func (*accepterResource) Update(context.Context, resource.UpdateRequest, *resource.UpdateResponse) {
}

type accepterModel struct {
	ID           types.String `tfsdk:"id"`
	ApprovalCode types.String `tfsdk:"approval_code"`
	VPCID        types.String `tfsdk:"vpc_id"`
	PeerVPCID    types.String `tfsdk:"peer_vpc_id"`
	Status       types.String `tfsdk:"status"`
}

func (m *accepterModel) from(v *datadack.Peering) {
	m.ID, m.Status = types.StringValue(v.ID), types.StringValue(v.Status)
	m.VPCID, m.PeerVPCID = types.StringValue(v.AccepterVPCID), types.StringValue(v.RequesterVPCID)
}

func (*accepterResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Accepts a VPC peering that another account asked for with `datadack_vpc_peering`. Destroying this ends the peering for both accounts.",
		Attributes: map[string]schema.Attribute{
			"id": fw.Computed("The peering's id."),
			"approval_code": schema.StringAttribute{MarkdownDescription: "The code that the other account got. Changing it replaces the resource.", Required: true, Sensitive: true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()}},
			"vpc_id":      fw.Computed("The VPC in this account."),
			"peer_vpc_id": fw.Computed("The other account's VPC."),
			"status":      schema.StringAttribute{MarkdownDescription: "`active` once accepted.", Computed: true, PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()}},
		},
	}
}

func (r *accepterResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var m accepterModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	v, err := r.Client.Peerings.AcceptWithCode(ctx, m.ApprovalCode.ValueString())
	if err != nil {
		fw.AddError(&resp.Diagnostics, "accept the peering", err)
		return
	}
	m.from(v)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}
