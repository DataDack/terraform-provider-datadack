package vpc

import (
	"context"

	datadack "github.com/DataDack/datadack-go"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	fw "github.com/DataDack/terraform-provider-datadack/internal/framework"
)

type peeringResource struct{ fw.WithClient }

// NewVPCPeering is the datadack_vpc_peering resource.
func NewVPCPeering() resource.Resource { return &peeringResource{} }

var _ fw.Resource = (*peeringResource)(nil)

func (*peeringResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_vpc_peering"
}

func (*peeringResource) Updatable() []string { return []string{"auto_accept"} }

func (r *peeringResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var m peeringModel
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

func (r *peeringResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var m peeringModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.Client.Peerings.Delete(ctx, m.ID.ValueString()); err != nil {
		fw.AddError(&resp.Diagnostics, "delete the peering", err)
	}
}

func (*peeringResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

type peeringModel struct {
	ID           types.String `tfsdk:"id"`
	Name         types.String `tfsdk:"name"`
	VPCID        types.String `tfsdk:"vpc_id"`
	PeerVPCID    types.String `tfsdk:"peer_vpc_id"`
	AutoAccept   types.Bool   `tfsdk:"auto_accept"`
	Status       types.String `tfsdk:"status"`
	ApprovalCode types.String `tfsdk:"approval_code"`
}

func (m *peeringModel) from(v *datadack.Peering) {
	m.ID, m.Name = types.StringValue(v.ID), fw.OptionalString(v.Name)
	m.VPCID, m.PeerVPCID, m.Status = types.StringValue(v.RequesterVPCID), types.StringValue(v.AccepterVPCID), types.StringValue(v.Status)
	if m.AutoAccept.IsNull() { // after an import
		m.AutoAccept = types.BoolValue(false)
	}
}

func (*peeringResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Connects two VPCs of one region privately. Their address ranges must not overlap, and a peering does not lead on to a third VPC.\n\n" +
			"With `auto_accept` it works at once when both VPCs are in this account. For a VPC of another account, give `approval_code` to that account, " +
			"which accepts with `datadack_vpc_peering_accepter`. Security groups still decide what each VM accepts.",
		Attributes: map[string]schema.Attribute{
			"id":          fw.ID(),
			"name":        fw.Replaced("The peering's name.", stringvalidator.LengthBetween(1, 100)),
			"vpc_id":      fw.Fixed("The VPC in this account that asks for the peering."),
			"peer_vpc_id": fw.Fixed("The other VPC."),
			"auto_accept": schema.BoolAttribute{MarkdownDescription: "Whether to accept the peering too. Only for two VPCs of this account. Off by default. Turning it off later does not end the peering.",
				Optional: true, Computed: true, Default: booldefault.StaticBool(false)},
			"status": schema.StringAttribute{MarkdownDescription: "`pending_acceptance`, `active` or `rejected`.", Computed: true},
			"approval_code": schema.StringAttribute{MarkdownDescription: "What the other account accepts with. It works once, for 7 days. Not set when both VPCs are in this account, or after an import.",
				Computed: true, Sensitive: true, PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()}},
		},
	}
}

func (r *peeringResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var m peeringModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	v, code, err := r.Client.Peerings.Create(ctx, datadack.PeeringCreate{Name: m.Name.ValueString(), RequesterVPCID: m.VPCID.ValueString(), AccepterVPCID: m.PeerVPCID.ValueString()})
	if err != nil {
		fw.AddError(&resp.Diagnostics, "create the peering", err)
		return
	}
	m.from(v)
	m.ApprovalCode = fw.OptionalString(code)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
	if m.AutoAccept.ValueBool() {
		if v, err = r.Client.Peerings.Accept(ctx, v.ID); err != nil {
			fw.AddError(&resp.Diagnostics, "accept the peering", err)
			return
		}
		m.from(v)
		resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
	}
}

func (r *peeringResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var m peeringModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	v, err := r.Client.Peerings.Get(ctx, m.ID.ValueString())
	if err == nil && m.AutoAccept.ValueBool() && v.Status == datadack.PeeringPending {
		v, err = r.Client.Peerings.Accept(ctx, v.ID)
	}
	if err != nil {
		fw.AddError(&resp.Diagnostics, "accept the peering", err)
		return
	}
	m.from(v)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}
