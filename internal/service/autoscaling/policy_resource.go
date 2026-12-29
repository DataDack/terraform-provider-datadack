package autoscaling

import (
	"context"

	datadack "github.com/DataDack/datadack-go"
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/float64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	fw "github.com/DataDack/terraform-provider-datadack/internal/framework"
)

type policyResource struct{ fw.WithClient }

// NewPolicy is the datadack_autoscaling_policy resource.
func NewPolicy() resource.Resource { return &policyResource{} }

var (
	_ fw.Resource                         = (*policyResource)(nil)
	_ resource.ResourceWithValidateConfig = (*policyResource)(nil)
)

type policyModel struct {
	ID          types.String  `tfsdk:"id"`
	GroupID     types.String  `tfsdk:"autoscaling_group_id"`
	Name        types.String  `tfsdk:"name"`
	Type        types.String  `tfsdk:"type"`
	Metric      types.String  `tfsdk:"metric"`
	TargetValue types.Float64 `tfsdk:"target_value"`
	Adjustment  types.Int64   `tfsdk:"adjustment"`
	ScaleIn     types.Int64   `tfsdk:"scale_in_cooldown_seconds"`
	ScaleOut    types.Int64   `tfsdk:"scale_out_cooldown_seconds"`
}

func (m *policyModel) from(p *datadack.ScalingPolicy) {
	m.ID = types.StringValue(p.ID)
	m.Name = types.StringValue(p.Name)
	m.Type = types.StringValue(p.Type)
	m.Metric = types.StringValue(p.Metric)
	m.TargetValue = types.Float64Value(p.TargetValue)
	m.Adjustment = types.Int64Null()
	if p.Type != datadack.TargetTracking {
		m.Adjustment = types.Int64Value(int64(p.Adjustment))
	}
	m.ScaleIn = types.Int64Value(int64(p.ScaleInCooldownS))
	m.ScaleOut = types.Int64Value(int64(p.ScaleOutCooldownS))
}

func (*policyResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_autoscaling_policy"
}

func (*policyResource) Updatable() []string { return nil }

func fixedSeconds(description string, byDefault int64) schema.Int64Attribute {
	a := number(description+" Changing it replaces the resource.", byDefault)
	a.PlanModifiers = []planmodifier.Int64{int64planmodifier.RequiresReplace()}
	return a
}

func (*policyResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "A rule that resizes a `datadack_autoscaling_group` by how busy its VMs are. Leave the group's `desired_size` out, or Terraform undoes the scaling.",
		Attributes: map[string]schema.Attribute{
			"id":                   fw.ID(),
			"autoscaling_group_id": fw.Fixed("The group to resize."),
			"name":                 fw.Fixed("The policy's name, 2 to 100 characters.", fw.NameRules()...),
			"type": schema.StringAttribute{MarkdownDescription: "`target_tracking` (the default) adds and removes VMs to keep the metric at `target_value`. `simple_scaling` changes the size by `adjustment` when the metric passes it. Changing it replaces the resource.",
				Optional: true, Computed: true, Default: stringdefault.StaticString(datadack.TargetTracking), PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
				Validators: []validator.String{stringvalidator.OneOf(datadack.TargetTracking, datadack.SimpleScaling)}},
			"metric": fw.Fixed("What to look at, as the average over the group's VMs: `cpu_used_pct`, `ram_used_pct`, `net_in_bps`, `net_out_bps`, `disk_read_bps` or `disk_write_bps`.",
				stringvalidator.OneOf(datadack.MetricCPU, datadack.MetricMemory, datadack.MetricNetIn, datadack.MetricNetOut, datadack.MetricDiskRead, datadack.MetricDiskWrite)),
			"target_value": schema.Float64Attribute{MarkdownDescription: "The value to keep the metric at, or to act on, with at most two decimals. Changing it replaces the resource.", Required: true,
				PlanModifiers: []planmodifier.Float64{float64planmodifier.RequiresReplace()}, Validators: []validator.Float64{twoDecimals{}}},
			"adjustment": schema.Int64Attribute{MarkdownDescription: "For `simple_scaling`: how many VMs to add when the metric is above `target_value`. A negative number removes VMs when it is below. Changing it replaces the resource.", Optional: true,
				PlanModifiers: []planmodifier.Int64{int64planmodifier.RequiresReplace()}, Validators: []validator.Int64{int64validator.NoneOf(0)}},
			"scale_in_cooldown_seconds":  fixedSeconds("How long to wait after a change of size before removing VMs. 300 by default.", 300),
			"scale_out_cooldown_seconds": fixedSeconds("How long to wait after a change of size before adding VMs. 60 by default.", 60),
		},
	}
}

// twoDecimals accepts what DataDack keeps. It would round anything else, and
// every plan would show a difference.
type twoDecimals struct{}

func (twoDecimals) Description(context.Context) string {
	return "a number above 0 with at most two decimals"
}

func (v twoDecimals) MarkdownDescription(ctx context.Context) string { return v.Description(ctx) }

func (v twoDecimals) ValidateFloat64(ctx context.Context, req validator.Float64Request, resp *validator.Float64Response) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	n := req.ConfigValue.ValueFloat64()
	if n <= 0 || n != float64(int64(n*100+0.5))/100 {
		resp.Diagnostics.AddAttributeError(req.Path, "Not a valid value", "It must be "+v.Description(ctx)+".")
	}
}

func (*policyResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var kind types.String
	var by types.Int64
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("type"), &kind)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("adjustment"), &by)...)
	if kind.IsUnknown() || by.IsUnknown() {
		return
	}
	if simple := kind.ValueString() == datadack.SimpleScaling; simple == by.IsNull() {
		resp.Diagnostics.AddAttributeError(path.Root("adjustment"), "The adjustment does not fit the type", "adjustment is needed for simple_scaling, and only used there.")
	}
}

func (r *policyResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var m policyModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	p, err := r.Client.AutoScaling.CreatePolicy(ctx, m.GroupID.ValueString(), datadack.ScalingPolicyInput{Name: m.Name.ValueString(), Type: m.Type.ValueString(), Metric: m.Metric.ValueString(),
		TargetValue: m.TargetValue.ValueFloat64(), Adjustment: int(m.Adjustment.ValueInt64()), ScaleInCooldownS: int(m.ScaleIn.ValueInt64()), ScaleOutCooldownS: int(m.ScaleOut.ValueInt64())})
	if err != nil {
		fw.AddError(&resp.Diagnostics, "create the scaling policy", err)
		return
	}
	m.from(p)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *policyResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var m policyModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	p, err := r.Client.AutoScaling.GetPolicy(ctx, m.GroupID.ValueString(), m.ID.ValueString())
	if datadack.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		fw.AddError(&resp.Diagnostics, "read the scaling policy", err)
		return
	}
	m.from(p)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

// Update is never called: every field replaces the policy.
func (*policyResource) Update(context.Context, resource.UpdateRequest, *resource.UpdateResponse) {}

func (r *policyResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var m policyModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.Client.AutoScaling.DeletePolicy(ctx, m.GroupID.ValueString(), m.ID.ValueString()); err != nil {
		fw.AddError(&resp.Diagnostics, "delete the scaling policy", err)
	}
}

func (*policyResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	fw.ImportParts(ctx, req, resp, "autoscaling_group_id", "id")
}
