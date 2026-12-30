package serverless

import (
	"context"
	"regexp"
	"strings"

	datadack "github.com/DataDack/datadack-go"
	"github.com/hashicorp/terraform-plugin-framework-validators/mapvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/mapplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	fw "github.com/DataDack/terraform-provider-datadack/internal/framework"
)

type urlResource struct{ fw.WithClient }

// NewURL is the datadack_function_url resource.
func NewURL() resource.Resource { return &urlResource{} }

var _ fw.Resource = (*urlResource)(nil)

type urlModel struct {
	ID            types.String `tfsdk:"id"`
	Function      types.String `tfsdk:"function_name"`
	Authorization types.String `tfsdk:"authorization"`
	URL           types.String `tfsdk:"url"`
}

var authorizations = map[string]string{"none": datadack.FunctionPublic, "signed": datadack.FunctionSigned}

func (m *urlModel) from(v *datadack.FunctionURL) {
	m.ID, m.Function, m.URL = types.StringValue(v.Domain), types.StringValue(v.FunctionName), types.StringValue("https://"+v.Domain+"/")
	m.Authorization = types.StringValue("none")
	if v.AuthType != datadack.FunctionPublic {
		m.Authorization = types.StringValue("signed")
	}
}

func (*urlResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_function_url"
}

func (*urlResource) Updatable() []string { return nil }

func (*urlResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "A web address that calls a `datadack_function`. DataDack chooses the address, and a new one is another address.",
		Attributes: map[string]schema.Attribute{
			"id":            fw.Computed("The host name of the address."),
			"function_name": fw.Fixed("The function that it calls."),
			"authorization": fw.Fixed("Who may call it: `none` for everyone on the internet, or `signed` for requests that are signed with an access key of the account.", stringvalidator.OneOf("none", "signed")),
			"url":           fw.Computed("The address."),
		},
	}
}

func (r *urlResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var m urlModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	v, err := r.Client.Functions.CreateURL(ctx, m.Function.ValueString(), authorizations[m.Authorization.ValueString()])
	if err != nil {
		fw.AddError(&resp.Diagnostics, "create the address", err)
		return
	}
	m.from(v)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *urlResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var m urlModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	v, err := r.Client.Functions.GetURL(ctx, m.Function.ValueString(), m.ID.ValueString())
	if datadack.IsNotFound(err) || err == nil && v == nil { // the function or the address is gone
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		fw.AddError(&resp.Diagnostics, "read the address", err)
		return
	}
	m.from(v)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

// Update is never called: every field replaces the resource.
func (*urlResource) Update(context.Context, resource.UpdateRequest, *resource.UpdateResponse) {}

func (r *urlResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var m urlModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.Client.Functions.DeleteURL(ctx, m.ID.ValueString()); err != nil {
		fw.AddError(&resp.Diagnostics, "delete the address", err)
	}
}

func (*urlResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	fw.ImportParts(ctx, req, resp, "function_name", "id")
}

type scheduleResource struct{ fw.WithClient }

// NewSchedule is the datadack_function_schedule resource.
func NewSchedule() resource.Resource { return &scheduleResource{} }

var _ fw.Resource = (*scheduleResource)(nil)

type scheduleModel struct {
	ID       types.String `tfsdk:"id"`
	Function types.String `tfsdk:"function_name"`
	Name     types.String `tfsdk:"name"`
	Schedule types.String `tfsdk:"schedule"`
	Event    types.Map    `tfsdk:"event"`
}

func (m *scheduleModel) from(v *datadack.FunctionSchedule) {
	m.ID, m.Function, m.Name = types.StringValue(v.ID), types.StringValue(v.FunctionName), types.StringValue(v.Name)
	m.Schedule, m.Event = types.StringValue(v.Schedule), texts(v.Payload)
}

func (*scheduleResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_function_schedule"
}

func (*scheduleResource) Updatable() []string { return nil }

// schedules are the forms that the server knows. It takes no other cron line
// than one for a time of day.
var schedules = regexp.MustCompile(`^(rate\([1-9][0-9]* (second|minute|hour|day)s?\)|([0-9]|[1-5][0-9]) ([0-9]|1[0-9]|2[0-3]) \* \* \*)$`)

func (*scheduleResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Calls a `datadack_function` again and again.",
		Attributes: map[string]schema.Attribute{
			"id":            fw.ID(),
			"function_name": fw.Fixed("The function that it calls."),
			"name":          fw.Fixed("The schedule's name.", stringvalidator.LengthBetween(1, 128)),
			"schedule": fw.Fixed("When: `rate(5 minutes)`, with seconds, minutes, hours or days, or `30 4 * * *` for a time of every day, which is 04:30 UTC. Other cron lines are not supported.",
				stringvalidator.RegexMatches(schedules, "must be like rate(5 minutes), or a minute, an hour and three stars, like 30 4 * * *")),
			"event": schema.MapAttribute{MarkdownDescription: "What the function gets as its event. Changing it replaces the resource.", Optional: true, ElementType: types.StringType,
				PlanModifiers: []planmodifier.Map{mapplanmodifier.RequiresReplace()}, Validators: []validator.Map{mapvalidator.SizeAtLeast(1)}},
		},
	}
}

func (r *scheduleResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var m scheduleModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	in := datadack.FunctionSchedule{FunctionName: m.Function.ValueString(), Name: m.Name.ValueString(), Type: "cron", Schedule: m.Schedule.ValueString(), Payload: textMap(m.Event)}
	if strings.HasPrefix(in.Schedule, "rate(") {
		in.Type = "rate"
	}
	v, err := r.Client.Functions.CreateSchedule(ctx, in)
	if err != nil {
		fw.AddError(&resp.Diagnostics, "create the schedule", err)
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
	v, err := r.Client.Functions.GetSchedule(ctx, m.ID.ValueString())
	if err != nil {
		fw.AddError(&resp.Diagnostics, "read the schedule", err)
		return
	}
	if v == nil {
		resp.State.RemoveResource(ctx)
		return
	}
	m.from(v)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

// Update is never called: every field replaces the resource.
func (*scheduleResource) Update(context.Context, resource.UpdateRequest, *resource.UpdateResponse) {}

func (r *scheduleResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var m scheduleModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.Client.Functions.DeleteSchedule(ctx, m.ID.ValueString()); err != nil {
		fw.AddError(&resp.Diagnostics, "delete the schedule", err)
	}
}

func (*scheduleResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
