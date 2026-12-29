package autoscaling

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
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	fw "github.com/DataDack/terraform-provider-datadack/internal/framework"
)

type scheduleResource struct{ fw.WithClient }

// NewSchedule is the datadack_autoscaling_schedule resource.
func NewSchedule() resource.Resource { return &scheduleResource{} }

var _ fw.Resource = (*scheduleResource)(nil)

type scheduleModel struct {
	ID          types.String `tfsdk:"id"`
	GroupID     types.String `tfsdk:"autoscaling_group_id"`
	Name        types.String `tfsdk:"name"`
	Cron        types.String `tfsdk:"cron"`
	TimeZone    types.String `tfsdk:"time_zone"`
	MinSize     types.Int64  `tfsdk:"min_size"`
	MaxSize     types.Int64  `tfsdk:"max_size"`
	DesiredSize types.Int64  `tfsdk:"desired_size"`
}

func (m *scheduleModel) from(p *datadack.Schedule) {
	size := func(n *int) types.Int64 {
		if n == nil {
			return types.Int64Null()
		}
		return types.Int64Value(int64(*n)) // 0 is a size too
	}
	m.ID = types.StringValue(p.ID)
	m.Name = types.StringValue(p.Name)
	m.Cron = types.StringValue(p.Cron)
	m.TimeZone = types.StringValue(p.Timezone)
	m.MinSize, m.MaxSize, m.DesiredSize = size(p.MinSize), size(p.MaxSize), size(p.DesiredSize)
}

func (*scheduleResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_autoscaling_schedule"
}

func (*scheduleResource) Updatable() []string { return nil }

func (*scheduleResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	size := func(what string, least int64, more ...validator.Int64) schema.Int64Attribute {
		return schema.Int64Attribute{MarkdownDescription: what + " Changing it replaces the resource.", Optional: true,
			PlanModifiers: []planmodifier.Int64{int64planmodifier.RequiresReplace()}, Validators: append(more, int64validator.AtLeast(least))}
	}
	resp.Schema = schema.Schema{
		MarkdownDescription: "Resizes a `datadack_autoscaling_group` at set times, such as every working day's morning. Give at least one size.\n\n" +
			"~> A schedule that sets `min_size` or `max_size` changes the group's own, which the next apply sets back. " +
			"Add those fields to `ignore_changes` in the group's `lifecycle` block.",
		Attributes: map[string]schema.Attribute{
			"id":                   fw.ID(),
			"autoscaling_group_id": fw.Fixed("The group to resize."),
			"name":                 fw.Fixed("The schedule's name, 2 to 100 characters.", fw.NameRules()...),
			"cron": fw.Fixed("When, as minute, hour, day of the month, month and day of the week. `0 9 * * 1-5` is 9:00 from Monday to Friday.",
				stringvalidator.RegexMatches(regexp.MustCompile(`^[0-9*,/-]+( [0-9*,/-]+){4}$`), "must have five fields of numbers, *, ranges, lists and steps, such as 0 9 * * 1-5")),
			"time_zone": schema.StringAttribute{MarkdownDescription: "The time zone of `cron`, such as `Asia/Kolkata`. `UTC` by default. Changing it replaces the resource.", Optional: true, Computed: true,
				Default: stringdefault.StaticString("UTC"), PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()}, Validators: []validator.String{stringvalidator.LengthAtLeast(1)}},
			"min_size":     size("The group's `min_size` from then on.", 0, int64validator.AtLeastOneOf(path.MatchRoot("min_size"), path.MatchRoot("max_size"), path.MatchRoot("desired_size"))),
			"max_size":     size("The group's `max_size` from then on.", 1),
			"desired_size": size("How many VMs the group has from then on, until something else changes it.", 0),
		},
	}
}

func (r *scheduleResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var m scheduleModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	p, err := r.Client.AutoScaling.CreateSchedule(ctx, m.GroupID.ValueString(), datadack.ScheduleInput{Name: m.Name.ValueString(), Cron: m.Cron.ValueString(), Timezone: m.TimeZone.ValueString(),
		MinSize: fw.Int(m.MinSize), MaxSize: fw.Int(m.MaxSize), DesiredSize: fw.Int(m.DesiredSize)})
	if err != nil {
		fw.AddError(&resp.Diagnostics, "create the schedule", err)
		return
	}
	m.from(p)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *scheduleResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var m scheduleModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	p, err := r.Client.AutoScaling.GetSchedule(ctx, m.GroupID.ValueString(), m.ID.ValueString())
	if datadack.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		fw.AddError(&resp.Diagnostics, "read the schedule", err)
		return
	}
	m.from(p)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

// Update is never called: every field replaces the schedule.
func (*scheduleResource) Update(context.Context, resource.UpdateRequest, *resource.UpdateResponse) {}

func (r *scheduleResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var m scheduleModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.Client.AutoScaling.DeleteSchedule(ctx, m.GroupID.ValueString(), m.ID.ValueString()); err != nil {
		fw.AddError(&resp.Diagnostics, "delete the schedule", err)
	}
}

func (*scheduleResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	fw.ImportParts(ctx, req, resp, "autoscaling_group_id", "id")
}
