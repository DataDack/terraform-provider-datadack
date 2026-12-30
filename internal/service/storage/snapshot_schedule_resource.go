package storage

import (
	"context"
	"regexp"

	datadack "github.com/DataDack/datadack-go"
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	fw "github.com/DataDack/terraform-provider-datadack/internal/framework"
)

type scheduleResource struct{ fw.WithClient }

// NewSnapshotSchedule is the datadack_snapshot_schedule resource.
func NewSnapshotSchedule() resource.Resource { return &scheduleResource{} }

var (
	_ fw.Resource                         = (*scheduleResource)(nil)
	_ resource.ResourceWithValidateConfig = (*scheduleResource)(nil)
)

type scheduleModel struct {
	ID          types.String `tfsdk:"id"`
	Name        types.String `tfsdk:"name"`
	Description types.String `tfsdk:"description"`
	Frequency   types.String `tfsdk:"frequency"`
	EveryHours  types.Int64  `tfsdk:"interval_hours"`
	TimeOfDay   types.String `tfsdk:"time_of_day"`
	DaysOfWeek  types.Set    `tfsdk:"days_of_week"`
	TimeZone    types.String `tfsdk:"time_zone"`
	KeepCount   types.Int64  `tfsdk:"keep_count"`
	KeepDays    types.Int64  `tfsdk:"keep_days"`
	Enabled     types.Bool   `tfsdk:"enabled"`
}

func (m *scheduleModel) from(v *datadack.SnapshotSchedule) {
	m.ID, m.Name, m.Description = types.StringValue(v.ID), types.StringValue(v.Name), fw.OptionalString(v.Description)
	m.Frequency, m.EveryHours = types.StringValue(v.Frequency), fw.OptionalInt(v.IntervalHours)
	m.TimeOfDay, m.DaysOfWeek = fw.OptionalString(v.TimeOfDay), fw.SetOf(v.Days())
	m.TimeZone, m.Enabled = types.StringValue(v.Timezone), types.BoolValue(v.Status == datadack.ScheduleActive)
	m.KeepCount, m.KeepDays = fw.OptionalInt(v.RetentionCount), fw.OptionalInt(v.RetentionDays)
}

func (m *scheduleModel) input() datadack.SnapshotScheduleInput {
	return datadack.SnapshotScheduleInput{Name: m.Name.ValueString(), Description: m.Description.ValueString(), Frequency: m.Frequency.ValueString(),
		IntervalHours: int(m.EveryHours.ValueInt64()), TimeOfDay: m.TimeOfDay.ValueString(), DaysOfWeek: fw.Strings(m.DaysOfWeek), Timezone: m.TimeZone.ValueString(),
		RetentionCount: int(m.KeepCount.ValueInt64()), RetentionDays: int(m.KeepDays.ValueInt64())}
}

func (*scheduleResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_snapshot_schedule"
}

func (*scheduleResource) Updatable() []string {
	return []string{"name", "description", "frequency", "interval_hours", "time_of_day", "days_of_week", "time_zone", "keep_count", "keep_days", "enabled"}
}

func (*scheduleResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Takes snapshots of VMs at fixed times and deletes the old ones. " +
			"Give it to a VM with a `datadack_snapshot_schedule_attachment`. The schedule is free, its snapshots are billed as others are.\n\n" +
			"Destroying a schedule keeps the snapshots that it took.",
		Attributes: map[string]schema.Attribute{
			"id":          fw.ID(),
			"name":        fw.RequiredName("schedule"),
			"description": about("schedule"),
			"frequency":   schema.StringAttribute{MarkdownDescription: "`hourly`, `daily` or `weekly`.", Required: true, Validators: []validator.String{stringvalidator.OneOf(datadack.Hourly, datadack.Daily, datadack.Weekly)}},
			"interval_hours": schema.Int64Attribute{MarkdownDescription: "For `hourly`: the hours between two snapshots, one of 1, 2, 3, 4, 6, 8, 12 and 24. 6 is at 0:00, 6:00, 12:00 and 18:00.",
				Optional: true, Validators: []validator.Int64{int64validator.OneOf(1, 2, 3, 4, 6, 8, 12, 24)}},
			"time_of_day": schema.StringAttribute{MarkdownDescription: "For `daily` and `weekly`: when, such as `03:30`.",
				Optional: true, Validators: []validator.String{stringvalidator.RegexMatches(regexp.MustCompile(`^([01][0-9]|2[0-3]):[0-5][0-9]$`), "must be a time from 00:00 to 23:59")}},
			"days_of_week": fw.OptionalSet("For `weekly`: the days, of `mon`, `tue`, `wed`, `thu`, `fri`, `sat` and `sun`.",
				setvalidator.ValueStringsAre(stringvalidator.OneOf("mon", "tue", "wed", "thu", "fri", "sat", "sun"))),
			"time_zone": schema.StringAttribute{MarkdownDescription: "The time zone of the times, such as `Europe/Berlin`. `Asia/Kolkata` by default.",
				Optional: true, Computed: true, Default: stringdefault.StaticString("Asia/Kolkata"), Validators: []validator.String{stringvalidator.LengthBetween(1, 64)}},
			"keep_count": schema.Int64Attribute{MarkdownDescription: "How many of its snapshots to keep of each VM, up to 10, which is the most a VM can have. Give this, `keep_days` or both.",
				Optional: true, Validators: []validator.Int64{int64validator.Between(1, 10), int64validator.AtLeastOneOf(path.MatchRoot("keep_count"), path.MatchRoot("keep_days"))}},
			"keep_days": schema.Int64Attribute{MarkdownDescription: "How many days to keep its snapshots.", Optional: true, Validators: []validator.Int64{int64validator.Between(1, 3650)}},
			"enabled": schema.BoolAttribute{MarkdownDescription: "Whether it takes snapshots. True by default. Times that pass while it is off are not made up for.",
				Optional: true, Computed: true, Default: booldefault.StaticBool(true)},
		},
	}
}

func (*scheduleResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var m scheduleModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() || m.Frequency.IsUnknown() {
		return
	}
	f := m.Frequency.ValueString()
	for _, a := range []struct {
		name  string
		value attr.Value
		needs bool
	}{{"interval_hours", m.EveryHours, f == datadack.Hourly}, {"time_of_day", m.TimeOfDay, f != datadack.Hourly}, {"days_of_week", m.DaysOfWeek, f == datadack.Weekly}} {
		if a.needs == a.value.IsNull() {
			title := "Not for this frequency"
			text := "A schedule that runs " + f + " has no " + a.name + "."
			if a.needs {
				title, text = "Missing for this frequency", "A schedule that runs "+f+" needs "+a.name+"."
			}
			resp.Diagnostics.AddAttributeError(path.Root(a.name), title, text)
		}
	}
}

// become pauses or starts the schedule when it is not as wanted.
func (r *scheduleResource) become(ctx context.Context, v *datadack.SnapshotSchedule, enabled bool) (*datadack.SnapshotSchedule, error) {
	want := datadack.SchedulePaused
	if enabled {
		want = datadack.ScheduleActive
	}
	if v.Status == want {
		return v, nil
	}
	return r.Client.Snapshots.SetScheduleStatus(ctx, v.ID, want)
}

func (r *scheduleResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var m scheduleModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	enabled := m.Enabled.ValueBool()
	v, err := r.Client.Snapshots.CreateSchedule(ctx, m.input())
	if err != nil {
		fw.AddError(&resp.Diagnostics, "create the snapshot schedule", err)
		return
	}
	m.from(v)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
	if v, err = r.become(ctx, v, enabled); err != nil {
		fw.AddError(&resp.Diagnostics, "turn the snapshot schedule off", err)
		return
	}
	m.from(v)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *scheduleResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var m scheduleModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	v, err := r.Client.Snapshots.GetSchedule(ctx, m.ID.ValueString())
	if datadack.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		fw.AddError(&resp.Diagnostics, "read the snapshot schedule", err)
		return
	}
	m.from(v)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *scheduleResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var m scheduleModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	v, err := r.Client.Snapshots.UpdateSchedule(ctx, m.ID.ValueString(), m.input())
	if err == nil {
		v, err = r.become(ctx, v, m.Enabled.ValueBool())
	}
	if err != nil {
		fw.AddError(&resp.Diagnostics, "update the snapshot schedule", err)
		return
	}
	m.from(v)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *scheduleResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var m scheduleModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.Client.Snapshots.DeleteSchedule(ctx, m.ID.ValueString()); err != nil {
		fw.AddError(&resp.Diagnostics, "delete the snapshot schedule", err)
	}
}

func (*scheduleResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
