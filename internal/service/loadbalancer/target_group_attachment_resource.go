package loadbalancer

import (
	"context"
	"regexp"

	datadack "github.com/DataDack/datadack-go"
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	fw "github.com/DataDack/terraform-provider-datadack/internal/framework"
)

var pathRule = stringvalidator.RegexMatches(regexp.MustCompile(`^/`), "must begin with /")

type attachmentResource struct{ fw.WithClient }

// NewTargetGroupAttachment is the datadack_target_group_attachment resource.
func NewTargetGroupAttachment() resource.Resource { return &attachmentResource{} }

var _ fw.Resource = (*attachmentResource)(nil)

type attachmentModel struct {
	ID            types.String `tfsdk:"id"`
	TargetGroupID types.String `tfsdk:"target_group_id"`
	VMID          types.String `tfsdk:"vm_id"`
	IPAddress     types.String `tfsdk:"ip_address"`
	Port          types.Int64  `tfsdk:"port"`
}

func (m *attachmentModel) from(t *datadack.Target) {
	m.ID = types.StringValue(t.ID)
	// A VM's target may also show the address that is used for it.
	m.VMID, m.IPAddress = fw.OptionalString(t.VMID), types.StringNull()
	if t.VMID == "" {
		m.IPAddress = fw.OptionalString(t.IPAddress)
	}
	m.Port = types.Int64Value(int64(t.Port))
}

func (*attachmentResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_target_group_attachment"
}

func (*attachmentResource) Updatable() []string { return nil }

func (*attachmentResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Puts a VM, or an address, into a `datadack_target_group`. VMs of an auto scaling group are not put in here: name the target group in the group's `target_group_ids`.",
		Attributes: map[string]schema.Attribute{
			"id":              fw.ID(),
			"target_group_id": fw.Fixed("The target group."),
			"vm_id":           fw.Replaced("The VM, which must be in a subnet of the target group's VPC. Give this or `ip_address`.", stringvalidator.ExactlyOneOf(path.MatchRoot("vm_id"), path.MatchRoot("ip_address"))),
			"ip_address":      fw.Replaced("A private address in the target group's VPC. Give this or `vm_id`.", stringvalidator.LengthAtLeast(1)),
			"port": schema.Int64Attribute{MarkdownDescription: "The port, if it is another one than the target group's. Changing it replaces the resource.", Optional: true, Computed: true,
				PlanModifiers: []planmodifier.Int64{int64planmodifier.RequiresReplaceIfConfigured(), int64planmodifier.UseStateForUnknown()}, Validators: []validator.Int64{int64validator.Between(1, 65535)}},
		},
	}
}

func (r *attachmentResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var m attachmentModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	t, err := r.Client.TargetGroups.AddTarget(ctx, m.TargetGroupID.ValueString(), datadack.TargetInput{VMID: m.VMID.ValueString(), IPAddress: m.IPAddress.ValueString(), Port: int(m.Port.ValueInt64())})
	if err != nil {
		fw.AddError(&resp.Diagnostics, "add the target", err)
		return
	}
	m.from(t)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *attachmentResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var m attachmentModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	t, err := r.Client.TargetGroups.GetTarget(ctx, m.TargetGroupID.ValueString(), m.ID.ValueString())
	if datadack.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		fw.AddError(&resp.Diagnostics, "read the target", err)
		return
	}
	m.from(t)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

// Update is never called: every field replaces the target.
func (*attachmentResource) Update(context.Context, resource.UpdateRequest, *resource.UpdateResponse) {
}

func (r *attachmentResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var m attachmentModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.Client.TargetGroups.RemoveTarget(ctx, m.TargetGroupID.ValueString(), m.ID.ValueString()); err != nil {
		fw.AddError(&resp.Diagnostics, "remove the target", err)
	}
}

func (*attachmentResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	fw.ImportParts(ctx, req, resp, "target_group_id", "id")
}
