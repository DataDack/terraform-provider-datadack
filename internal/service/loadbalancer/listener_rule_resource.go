package loadbalancer

import (
	"context"
	"regexp"

	datadack "github.com/DataDack/datadack-go"
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	fw "github.com/DataDack/terraform-provider-datadack/internal/framework"
)

type ruleResource struct{ fw.WithClient }

// NewListenerRule is the datadack_load_balancer_listener_rule resource.
func NewListenerRule() resource.Resource { return &ruleResource{} }

var _ fw.Resource = (*ruleResource)(nil)

type ruleModel struct {
	ID             types.String `tfsdk:"id"`
	LoadBalancerID types.String `tfsdk:"load_balancer_id"`
	ListenerID     types.String `tfsdk:"listener_id"`
	Priority       types.Int64  `tfsdk:"priority"`
	Hosts          types.Set    `tfsdk:"hosts"`
	TargetGroupID  types.String `tfsdk:"target_group_id"`
}

func (m *ruleModel) from(l *datadack.ListenerRule) {
	m.ID = types.StringValue(l.ID)
	m.Priority = types.Int64Value(int64(l.Priority))
	m.Hosts = fw.SetOf(l.Hosts)
	m.TargetGroupID = types.StringValue(l.TargetGroupID)
}

func (m *ruleModel) input() datadack.ListenerRuleInput {
	return datadack.ListenerRuleInput{Priority: int(m.Priority.ValueInt64()), Hosts: fw.Strings(m.Hosts), TargetGroupID: m.TargetGroupID.ValueString()}
}

func (*ruleResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_load_balancer_listener_rule"
}

func (*ruleResource) Updatable() []string { return []string{"priority", "hosts", "target_group_id"} }

func (*ruleResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Sends a listener's traffic for some host names to another target group.",
		Attributes: map[string]schema.Attribute{
			"id":               fw.ID(),
			"load_balancer_id": fw.Fixed("The listener's load balancer."),
			"listener_id":      fw.Fixed("The listener."),
			"priority":         schema.Int64Attribute{MarkdownDescription: "The order in which rules are tried, the lowest first. 1 to 50000, and each once on a listener.", Required: true, Validators: []validator.Int64{int64validator.Between(1, 50000)}},
			"hosts": schema.SetAttribute{MarkdownDescription: "1 to 5 host names, such as `shop.example.com` or `*.example.com`, in lower case.", ElementType: types.StringType, Required: true,
				Validators: []validator.Set{setvalidator.SizeBetween(1, 5), setvalidator.ValueStringsAre(stringvalidator.LengthBetween(1, 253), stringvalidator.RegexMatches(regexp.MustCompile(`^[^A-Z\s]+$`), "must be in lower case"))}},
			"target_group_id": schema.StringAttribute{MarkdownDescription: "The target group that gets this traffic.", Required: true},
		},
	}
}

func (r *ruleResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var m ruleModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	l, err := r.Client.LoadBalancers.CreateRule(ctx, m.LoadBalancerID.ValueString(), m.ListenerID.ValueString(), m.input())
	if err != nil {
		fw.AddError(&resp.Diagnostics, "create the listener rule", err)
		return
	}
	m.from(l)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *ruleResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var m ruleModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	l, err := r.Client.LoadBalancers.GetRule(ctx, m.LoadBalancerID.ValueString(), m.ListenerID.ValueString(), m.ID.ValueString())
	if datadack.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		fw.AddError(&resp.Diagnostics, "read the listener rule", err)
		return
	}
	m.from(l)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *ruleResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var m ruleModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	l, err := r.Client.LoadBalancers.UpdateRule(ctx, m.LoadBalancerID.ValueString(), m.ListenerID.ValueString(), m.ID.ValueString(), m.input())
	if err != nil {
		fw.AddError(&resp.Diagnostics, "update the listener rule", err)
		return
	}
	m.from(l)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *ruleResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var m ruleModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.Client.LoadBalancers.DeleteRule(ctx, m.LoadBalancerID.ValueString(), m.ListenerID.ValueString(), m.ID.ValueString()); err != nil {
		fw.AddError(&resp.Diagnostics, "delete the listener rule", err)
	}
}

func (*ruleResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	fw.ImportParts(ctx, req, resp, "load_balancer_id", "listener_id", "id")
}
