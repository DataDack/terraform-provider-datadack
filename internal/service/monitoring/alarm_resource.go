// Package monitoring holds alarms and where they are sent.
package monitoring

import (
	"context"
	"reflect"

	datadack "github.com/DataDack/datadack-go"
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/mapvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/setdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	fw "github.com/DataDack/terraform-provider-datadack/internal/framework"
)

type alarmResource struct{ fw.WithClient }

// NewAlarm is the datadack_alarm resource.
func NewAlarm() resource.Resource { return &alarmResource{} }

var (
	_ fw.Resource                         = (*alarmResource)(nil)
	_ resource.ResourceWithValidateConfig = (*alarmResource)(nil)
)

type alarmModel struct {
	ID          types.String        `tfsdk:"id"`
	Name        types.String        `tfsdk:"name"`
	Description types.String        `tfsdk:"description"`
	Namespace   types.String        `tfsdk:"namespace"`
	Metric      types.String        `tfsdk:"metric"`
	Dimensions  types.Map           `tfsdk:"dimensions"`
	Statistic   types.String        `tfsdk:"statistic"`
	Period      types.Int64         `tfsdk:"period_seconds"`
	Evaluation  types.Int64         `tfsdk:"evaluation_periods"`
	Datapoints  types.Int64         `tfsdk:"datapoints_to_alarm"`
	Comparison  types.String        `tfsdk:"comparison"`
	Threshold   types.Float64       `tfsdk:"threshold"`
	MissingData types.String        `tfsdk:"missing_data"`
	Severity    types.String        `tfsdk:"severity"`
	Channels    []alarmChannelModel `tfsdk:"channel"`
	Enabled     types.Bool          `tfsdk:"enabled"`
}

type alarmChannelModel struct {
	ID types.String `tfsdk:"channel_id"`
	On types.Set    `tfsdk:"on"`
}

func (m *alarmModel) from(v *datadack.Alarm) {
	m.ID, m.Name, m.Description = types.StringValue(v.ID), types.StringValue(v.Name), fw.OptionalString(v.Description)
	m.Namespace, m.Metric, m.Statistic = types.StringValue(v.Namespace), types.StringValue(v.Metric), types.StringValue(v.Statistic)
	m.Dimensions = types.MapNull(types.StringType)
	if len(v.Dimensions) > 0 {
		rows := map[string]attr.Value{}
		for name, value := range v.Dimensions {
			rows[name] = types.StringValue(value)
		}
		m.Dimensions = types.MapValueMust(types.StringType, rows)
	}
	m.Period, m.Evaluation, m.Datapoints = types.Int64Value(int64(v.PeriodSeconds)), types.Int64Value(int64(v.EvaluationPeriods)), types.Int64Value(int64(v.DatapointsToAlarm))
	m.Comparison, m.Threshold = types.StringValue(v.Comparison), types.Float64Value(v.Threshold)
	m.MissingData, m.Severity, m.Enabled = types.StringValue(v.MissingData), types.StringValue(v.Severity), types.BoolValue(v.Enabled)
	m.Channels = nil
	for _, c := range v.Channels {
		m.Channels = append(m.Channels, alarmChannelModel{types.StringValue(c.ID), fw.SetOf(c.On)})
	}
}

func (m *alarmModel) input() datadack.AlarmInput {
	in := datadack.AlarmInput{Name: m.Name.ValueString(), Description: m.Description.ValueString(), Namespace: m.Namespace.ValueString(), Metric: m.Metric.ValueString(),
		Dimensions: map[string]string{}, Statistic: m.Statistic.ValueString(), PeriodSeconds: int(m.Period.ValueInt64()), EvaluationPeriods: int(m.Evaluation.ValueInt64()),
		DatapointsToAlarm: int(m.Datapoints.ValueInt64()), Comparison: m.Comparison.ValueString(), Threshold: m.Threshold.ValueFloat64(),
		MissingData: m.MissingData.ValueString(), Severity: m.Severity.ValueString(), Channels: []datadack.AlarmChannel{}}
	for name, value := range m.Dimensions.Elements() {
		in.Dimensions[name] = value.(types.String).ValueString()
	}
	if in.DatapointsToAlarm == 0 {
		in.DatapointsToAlarm = in.EvaluationPeriods
	}
	for _, c := range m.Channels {
		in.Channels = append(in.Channels, datadack.AlarmChannel{ID: c.ID.ValueString(), On: fw.Strings(c.On)})
	}
	return in
}

func (*alarmResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_alarm"
}

func (*alarmResource) Updatable() []string {
	return []string{"name", "description", "namespace", "metric", "dimensions", "statistic", "period_seconds", "evaluation_periods", "datapoints_to_alarm",
		"comparison", "threshold", "missing_data", "severity", "channel", "enabled"}
}

// text is an optional field with a default.
func text(description, byDefault string, of ...string) schema.StringAttribute {
	return schema.StringAttribute{MarkdownDescription: description, Optional: true, Computed: true, Default: stringdefault.StaticString(byDefault),
		Validators: []validator.String{stringvalidator.OneOf(of...)}}
}

func about(what string) schema.StringAttribute {
	return schema.StringAttribute{MarkdownDescription: "What the " + what + " is for.", Optional: true, Validators: []validator.String{stringvalidator.LengthBetween(1, 500)}}
}

func (*alarmResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Watches a metric, and tells its channels when a value stays beyond a threshold.\n\n" +
			"DataDack records metrics for the VMs of auto scaling groups, once a minute, in the namespace `pve/instance` with the dimension `instance_id`: " +
			"`cpu_used_pct`, `ram_used_pct`, `disk_read_bps`, `disk_write_bps`, `net_in_bps` and `net_out_bps`. " +
			"Programs can send metrics of their own to the API.\n\n" +
			"~> **An alarm on a metric that is not recorded never fires.** That includes other VMs than those of auto scaling groups. " +
			"Set `missing_data` to `breaching` to be told when values stop.",
		Attributes: map[string]schema.Attribute{
			"id":          fw.ID(),
			"name":        fw.RequiredName("alarm"),
			"description": about("alarm"),
			"namespace":   schema.StringAttribute{MarkdownDescription: "The metric's namespace, such as `pve/instance`.", Required: true, Validators: []validator.String{stringvalidator.LengthAtLeast(1)}},
			"metric":      schema.StringAttribute{MarkdownDescription: "The metric's name, such as `cpu_used_pct`.", Required: true, Validators: []validator.String{stringvalidator.LengthAtLeast(1)}},
			"dimensions": schema.MapAttribute{MarkdownDescription: "The metric's dimensions, exactly as it is recorded with them.", ElementType: types.StringType, Optional: true,
				Validators: []validator.Map{mapvalidator.SizeAtLeast(1)}},
			"statistic": schema.StringAttribute{MarkdownDescription: "What to make of the values of one period: `avg`, `sum`, `min`, `max`, `p95` or `p99`.", Required: true,
				Validators: []validator.String{stringvalidator.OneOf("avg", "sum", "min", "max", "p95", "p99")}},
			"period_seconds": schema.Int64Attribute{MarkdownDescription: "The length of a period: 60 or a multiple of it. 60 by default.", Optional: true, Computed: true,
				Default: int64default.StaticInt64(60), Validators: []validator.Int64{int64validator.AtLeast(60), minutes{}}},
			"evaluation_periods": schema.Int64Attribute{MarkdownDescription: "How many of the last periods to look at, 1 to 100.", Required: true, Validators: []validator.Int64{int64validator.Between(1, 100)}},
			"datapoints_to_alarm": schema.Int64Attribute{MarkdownDescription: "How many of those periods must be beyond the threshold. All by default.", Optional: true, Computed: true,
				Validators: []validator.Int64{int64validator.Between(1, 100)}},
			"comparison": schema.StringAttribute{MarkdownDescription: "When a value is beyond the threshold: `gt` (greater), `gte` (greater or equal), `lt` (less) or `lte` (less or equal).", Required: true,
				Validators: []validator.String{stringvalidator.OneOf("gt", "gte", "lt", "lte")}},
			"threshold": schema.Float64Attribute{MarkdownDescription: "The threshold.", Required: true},
			"missing_data": text("What a period without values counts as: `missing` (unknown), `ignore` (as before), `breaching` or `not_breaching`. `missing` by default.",
				"missing", "missing", "ignore", "breaching", "not_breaching"),
			"severity": text("`info`, `warning` or `critical`. A channel can leave out what is less severe. `warning` by default.", "warning", "info", "warning", "critical"),
			"channel": schema.SetNestedAttribute{MarkdownDescription: "Who is told.", Optional: true, Validators: []validator.Set{setvalidator.SizeAtLeast(1)},
				NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{
					"channel_id": schema.StringAttribute{MarkdownDescription: "The `datadack_alert_channel`.", Required: true},
					"on": schema.SetAttribute{MarkdownDescription: "The states that it is told about: `ALARM`, `OK` and `INSUFFICIENT_DATA`. The first two by default.", ElementType: types.StringType,
						Optional: true, Computed: true, Default: setdefault.StaticValue(fw.SetOf([]string{datadack.AlarmFiring, datadack.AlarmOK})),
						Validators: []validator.Set{setvalidator.SizeAtLeast(1), setvalidator.ValueStringsAre(stringvalidator.OneOf(datadack.AlarmFiring, datadack.AlarmOK, datadack.AlarmNoData))}},
				}}},
			"enabled": schema.BoolAttribute{MarkdownDescription: "Whether the alarm looks at the metric. True by default.", Optional: true, Computed: true, Default: booldefault.StaticBool(true)},
		},
	}
}

type minutes struct{}

func (minutes) Description(context.Context) string               { return "must be a multiple of 60" }
func (m minutes) MarkdownDescription(ctx context.Context) string { return m.Description(ctx) }

func (m minutes) ValidateInt64(ctx context.Context, req validator.Int64Request, resp *validator.Int64Response) {
	if !req.ConfigValue.IsUnknown() && req.ConfigValue.ValueInt64()%60 != 0 {
		resp.Diagnostics.AddAttributeError(req.Path, "Not whole minutes", "The value "+m.Description(ctx)+".")
	}
}

func (*alarmResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var all, some types.Int64
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("evaluation_periods"), &all)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("datapoints_to_alarm"), &some)...)
	if !all.IsUnknown() && !some.IsUnknown() && some.ValueInt64() > all.ValueInt64() {
		resp.Diagnostics.AddAttributeError(path.Root("datapoints_to_alarm"), "More than there are", "datapoints_to_alarm cannot be more than evaluation_periods.")
	}
}

func (r *alarmResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var m alarmModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	enabled := m.Enabled.ValueBool()
	v, err := r.Client.Alerts.CreateAlarm(ctx, m.input())
	if err != nil {
		fw.AddError(&resp.Diagnostics, "create the alarm", err)
		return
	}
	m.from(v)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
	if enabled {
		return
	}
	if err := r.Client.Alerts.EnableAlarm(ctx, v.ID, false); err != nil {
		fw.AddError(&resp.Diagnostics, "turn the alarm off", err)
		return
	}
	m.Enabled = types.BoolValue(false)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *alarmResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var id types.String
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("id"), &id)...)
	if resp.Diagnostics.HasError() {
		return
	}
	v, err := r.Client.Alerts.GetAlarm(ctx, id.ValueString())
	if datadack.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		fw.AddError(&resp.Diagnostics, "read the alarm", err)
		return
	}
	var m alarmModel
	m.from(v)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *alarmResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var m, had alarmModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &had)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id, enabled := m.ID.ValueString(), m.Enabled.ValueBool()
	// A change of the alarm itself makes it forget its state, so turning it on
	// or off is not one.
	if in := m.input(); !reflect.DeepEqual(in, had.input()) {
		if _, err := r.Client.Alerts.UpdateAlarm(ctx, id, in); err != nil {
			fw.AddError(&resp.Diagnostics, "update the alarm", err)
			return
		}
	}
	if enabled != had.Enabled.ValueBool() {
		if err := r.Client.Alerts.EnableAlarm(ctx, id, enabled); err != nil {
			fw.AddError(&resp.Diagnostics, "turn the alarm on or off", err)
			return
		}
	}
	v, err := r.Client.Alerts.GetAlarm(ctx, id)
	if err != nil {
		fw.AddError(&resp.Diagnostics, "read the alarm", err)
		return
	}
	m.from(v)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *alarmResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var id types.String
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("id"), &id)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.Client.Alerts.DeleteAlarm(ctx, id.ValueString()); err != nil {
		fw.AddError(&resp.Diagnostics, "delete the alarm", err)
	}
}

func (*alarmResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
