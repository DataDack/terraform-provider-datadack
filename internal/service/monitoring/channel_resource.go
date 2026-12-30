package monitoring

import (
	"context"
	"reflect"
	"regexp"
	"strings"

	datadack "github.com/DataDack/datadack-go"
	"github.com/hashicorp/terraform-plugin-framework-validators/objectvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	fw "github.com/DataDack/terraform-provider-datadack/internal/framework"
)

type channelResource struct{ fw.WithClient }

// NewChannel is the datadack_alert_channel resource.
func NewChannel() resource.Resource { return &channelResource{} }

var (
	_ fw.Resource                     = (*channelResource)(nil)
	_ resource.ResourceWithModifyPlan = (*channelResource)(nil)
)

type channelModel struct {
	ID          types.String  `tfsdk:"id"`
	Name        types.String  `tfsdk:"name"`
	MinSeverity types.String  `tfsdk:"min_severity"`
	Enabled     types.Bool    `tfsdk:"enabled"`
	Discord     *discordModel `tfsdk:"discord"`
	Webhook     *webhookModel `tfsdk:"webhook"`
	Jira        *jiraModel    `tfsdk:"jira"`
}

type discordModel struct {
	WebhookURL types.String `tfsdk:"webhook_url"`
}

type webhookModel struct {
	URL    types.String `tfsdk:"url"`
	Secret types.String `tfsdk:"secret"`
}

type jiraModel struct {
	BaseURL    types.String `tfsdk:"base_url"`
	Email      types.String `tfsdk:"email"`
	APIToken   types.String `tfsdk:"api_token"`
	ProjectKey types.String `tfsdk:"project_key"`
	IssueType  types.String `tfsdk:"issue_type"`
	Labels     types.Set    `tfsdk:"labels"`
}

// from leaves the target alone: the API does not give it back.
func (m *channelModel) from(v *datadack.Channel) {
	m.ID, m.Name = types.StringValue(v.ID), types.StringValue(v.Name)
	m.MinSeverity, m.Enabled = types.StringValue(v.MinSeverity), types.BoolValue(v.Enabled)
}

func (m *channelModel) target() datadack.ChannelTarget {
	var t datadack.ChannelTarget
	switch {
	case m.Discord != nil:
		t.Discord = &datadack.DiscordTarget{WebhookURL: m.Discord.WebhookURL.ValueString()}
	case m.Webhook != nil:
		t.Webhook = &datadack.WebhookTarget{URL: m.Webhook.URL.ValueString(), Secret: m.Webhook.Secret.ValueString()}
	case m.Jira != nil:
		t.Jira = &datadack.JiraTarget{BaseURL: m.Jira.BaseURL.ValueString(), Email: m.Jira.Email.ValueString(), APIToken: m.Jira.APIToken.ValueString(),
			ProjectKey: m.Jira.ProjectKey.ValueString(), IssueType: m.Jira.IssueType.ValueString(), Labels: fw.Strings(m.Jira.Labels)}
	}
	return t
}

func (*channelResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_alert_channel"
}

func (*channelResource) Updatable() []string {
	return []string{"name", "min_severity", "enabled", "discord", "webhook", "jira"}
}

func secret(description string, required bool) schema.StringAttribute {
	return schema.StringAttribute{MarkdownDescription: description, Required: required, Optional: !required, Sensitive: true, Validators: []validator.String{stringvalidator.LengthAtLeast(1)}}
}

func required(description string) schema.StringAttribute {
	return schema.StringAttribute{MarkdownDescription: description, Required: true, Validators: []validator.String{stringvalidator.LengthAtLeast(1)}}
}

func (*channelResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	https := stringvalidator.RegexMatches(regexp.MustCompile(`^https://[^/]`), "must begin with https://")
	discord, base := secret("The webhook's URL, from the settings of the Discord channel.", true), required("The address of the Jira site, such as `https://example.atlassian.net`.")
	discord.Validators, base.Validators = []validator.String{https}, []validator.String{https}
	hook := required("Where to send a POST request with the alert as JSON.")
	hook.Validators = []validator.String{https}
	resp.Schema = schema.Schema{
		MarkdownDescription: "Where alarms are sent: a Discord channel, a webhook of your own, or Jira. A `datadack_alarm` names the channels that it tells.\n\n" +
			"A new channel gets a test message. When that does not arrive, the channel is there all the same and Terraform warns.\n\n" +
			"DataDack does not give the target back, so a target that was changed in the console is not noticed. Its secrets are in the Terraform state.",
		Attributes: map[string]schema.Attribute{
			"id":           fw.ID(),
			"name":         fw.RequiredName("channel"),
			"min_severity": text("The least severe alarm that is sent: `info`, `warning` or `critical`. `warning` by default.", "warning", "info", "warning", "critical"),
			"enabled":      schema.BoolAttribute{MarkdownDescription: "Whether alarms are sent. True by default.", Optional: true, Computed: true, Default: booldefault.StaticBool(true)},
			"discord": schema.SingleNestedAttribute{MarkdownDescription: "A Discord channel. Give this, `webhook` or `jira`. Going from one to another makes a new channel.", Optional: true,
				Validators: []validator.Object{objectvalidator.ExactlyOneOf(path.MatchRoot("discord"), path.MatchRoot("webhook"), path.MatchRoot("jira"))},
				Attributes: map[string]schema.Attribute{"webhook_url": discord}},
			"webhook": schema.SingleNestedAttribute{MarkdownDescription: "A webhook of your own.", Optional: true, Attributes: map[string]schema.Attribute{
				"url":    hook,
				"secret": secret("A secret that signs each request, in the headers `X-DataDack-Signature` and `X-DataDack-Timestamp`.", false),
			}},
			"jira": schema.SingleNestedAttribute{MarkdownDescription: "Opens an issue in Jira for an alarm, and closes it when the alarm is over.", Optional: true, Attributes: map[string]schema.Attribute{
				"base_url":    base,
				"email":       required("The email address of the Jira user."),
				"api_token":   secret("An API token of that user.", true),
				"project_key": required("The key of the project, such as `OPS`."),
				"issue_type":  required("The type of the issues, such as `Task`."),
				"labels":      fw.OptionalSet("Labels of the issues."),
			}},
		},
	}
}

// ModifyPlan replaces a channel that becomes one of another type. One that was
// imported has no target yet, and gets it by an update.
func (*channelResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.State.Raw.IsNull() || req.Plan.Raw.IsNull() {
		return
	}
	for _, field := range []string{"discord", "webhook", "jira"} {
		var was, will types.Object
		resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root(field), &was)...)
		resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root(field), &will)...)
		if !was.IsNull() && will.IsNull() {
			resp.RequiresReplace = append(resp.RequiresReplace, path.Root(field))
		}
	}
}

func (r *channelResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var m channelModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	enabled := m.Enabled.ValueBool()
	v, err := r.Client.Alerts.CreateChannel(ctx, datadack.ChannelCreate{Name: m.Name.ValueString(), MinSeverity: m.MinSeverity.ValueString(), Target: m.target()})
	if err != nil {
		fw.AddError(&resp.Diagnostics, "create the alert channel", err)
		return
	}
	m.from(v)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
	if why, failed := strings.CutPrefix(v.LastDelivery, "failed: "); failed {
		resp.Diagnostics.AddWarning("The test message did not arrive", "The alert channel "+v.Name+" exists, but the message that DataDack sent to it failed: "+why+
			"\n\nCheck its target: alarms would fail in the same way.")
	}
	if enabled {
		return
	}
	if v, err = r.Client.Alerts.UpdateChannel(ctx, v.ID, datadack.ChannelUpdate{Enabled: &enabled}); err != nil {
		fw.AddError(&resp.Diagnostics, "turn the alert channel off", err)
		return
	}
	m.from(v)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *channelResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var m channelModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	v, err := r.Client.Alerts.GetChannel(ctx, m.ID.ValueString())
	if err != nil {
		fw.AddError(&resp.Diagnostics, "read the alert channel", err)
		return
	}
	if v == nil {
		resp.State.RemoveResource(ctx)
		return
	}
	m.from(v)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *channelResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var m, had channelModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &had)...)
	if resp.Diagnostics.HasError() {
		return
	}
	in := datadack.ChannelUpdate{Name: m.Name.ValueString(), MinSeverity: m.MinSeverity.ValueString(), Enabled: m.Enabled.ValueBoolPointer()}
	if t := m.target(); !reflect.DeepEqual(t, had.target()) {
		in.ChannelTarget = t
	}
	v, err := r.Client.Alerts.UpdateChannel(ctx, m.ID.ValueString(), in)
	if err != nil {
		fw.AddError(&resp.Diagnostics, "update the alert channel", err)
		return
	}
	m.from(v)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *channelResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var m channelModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.Client.Alerts.DeleteChannel(ctx, m.ID.ValueString()); err != nil {
		fw.AddError(&resp.Diagnostics, "delete the alert channel", err)
	}
}

func (*channelResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
