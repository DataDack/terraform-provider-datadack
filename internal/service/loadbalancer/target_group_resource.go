package loadbalancer

import (
	"context"

	datadack "github.com/DataDack/datadack-go"
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	fw "github.com/DataDack/terraform-provider-datadack/internal/framework"
)

type targetGroupResource struct{ fw.WithClient }

// NewTargetGroup is the datadack_target_group resource.
func NewTargetGroup() resource.Resource { return &targetGroupResource{} }

var _ fw.Resource = (*targetGroupResource)(nil)

type targetGroupModel struct {
	ID                 types.String `tfsdk:"id"`
	Name               types.String `tfsdk:"name"`
	VPCID              types.String `tfsdk:"vpc_id"`
	Protocol           types.String `tfsdk:"protocol"`
	Port               types.Int64  `tfsdk:"port"`
	Algorithm          types.String `tfsdk:"algorithm"`
	HealthCheckPath    types.String `tfsdk:"health_check_path"`
	HealthCheckSeconds types.Int64  `tfsdk:"health_check_interval_seconds"`
	Healthy            types.Int64  `tfsdk:"healthy_threshold"`
	Unhealthy          types.Int64  `tfsdk:"unhealthy_threshold"`
	ProxyProtocol      types.Bool   `tfsdk:"proxy_protocol"`
}

func (m *targetGroupModel) from(g *datadack.TargetGroup) {
	m.ID = types.StringValue(g.ID)
	m.Name = types.StringValue(g.Name)
	m.VPCID = types.StringValue(g.VPCID)
	m.Protocol = types.StringValue(g.Protocol)
	m.Port = types.Int64Value(int64(g.Port))
	m.Algorithm = types.StringValue(g.Algorithm)
	m.HealthCheckPath = types.StringValue(g.HealthCheckPath)
	m.HealthCheckSeconds = types.Int64Value(int64(g.HealthCheckIntervalS))
	m.Healthy = types.Int64Value(int64(g.HealthyThreshold))
	m.Unhealthy = types.Int64Value(int64(g.UnhealthyThreshold))
	m.ProxyProtocol = types.BoolValue(g.ProxyProtocol == "v2")
}

func (m *targetGroupModel) settings() datadack.TargetGroupSettings {
	proxy := "none"
	if m.ProxyProtocol.ValueBool() {
		proxy = "v2"
	}
	return datadack.TargetGroupSettings{Algorithm: m.Algorithm.ValueString(), HealthCheckPath: m.HealthCheckPath.ValueString(), HealthCheckIntervalS: int(m.HealthCheckSeconds.ValueInt64()),
		HealthyThreshold: int(m.Healthy.ValueInt64()), UnhealthyThreshold: int(m.Unhealthy.ValueInt64()), ProxyProtocol: proxy}
}

func (*targetGroupResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_target_group"
}

func (*targetGroupResource) Updatable() []string {
	return []string{"name", "algorithm", "health_check_path", "health_check_interval_seconds", "healthy_threshold", "unhealthy_threshold", "proxy_protocol"}
}

func (*targetGroupResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	number := func(description string, byDefault, low, high int64) schema.Int64Attribute {
		return schema.Int64Attribute{MarkdownDescription: description, Optional: true, Computed: true, Default: int64default.StaticInt64(byDefault), Validators: []validator.Int64{int64validator.Between(low, high)}}
	}
	resp.Schema = schema.Schema{
		MarkdownDescription: "VMs that a load balancer's listeners send traffic to. A `datadack_target_group_attachment` puts one VM in, and a `datadack_autoscaling_group` its own ones with `target_group_ids`.\n\n" +
			"~> When a field that replaces the group changes while a listener uses it, set `lifecycle { create_before_destroy = true }` here and change the name too: DataDack deletes no target group that is in use.",
		Attributes: map[string]schema.Attribute{
			"id":     fw.ID(),
			"name":   fw.RequiredName("target group"),
			"vpc_id": fw.Fixed("The VPC the targets are in."),
			"protocol": schema.StringAttribute{MarkdownDescription: "How the load balancer speaks to the targets: `HTTP` (the default) or `TCP`. Changing it replaces the resource.", Optional: true, Computed: true,
				Default: stringdefault.StaticString(datadack.ProtocolHTTP), PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()}, Validators: []validator.String{stringvalidator.OneOf(datadack.ProtocolHTTP, datadack.ProtocolTCP)}},
			"port": fw.FixedInt("The port the targets listen on.", int64validator.Between(1, 65535)),
			"algorithm": schema.StringAttribute{MarkdownDescription: "`round_robin` (the default), `least_connections`, or `ip_hash` to send a client to the same target each time.", Optional: true, Computed: true,
				Default: stringdefault.StaticString(datadack.RoundRobin), Validators: []validator.String{stringvalidator.OneOf(datadack.RoundRobin, datadack.LeastConnections, datadack.SourceIP)}},
			"health_check_path": schema.StringAttribute{MarkdownDescription: "The path that is asked for to see whether a target works. `/healthz` by default. A `TCP` group only checks that the port answers.", Optional: true, Computed: true,
				Default: stringdefault.StaticString("/healthz"), Validators: []validator.String{stringvalidator.LengthAtMost(255), pathRule}},
			"health_check_interval_seconds": number("How often each target is checked, 5 to 300. 30 by default.", 30, 5, 300),
			"healthy_threshold":             number("How many good checks in a row bring a target back, 1 to 10. 3 by default.", 3, 1, 10),
			"unhealthy_threshold":           number("How many failed checks in a row take a target out, 1 to 10. 3 by default.", 3, 1, 10),
			"proxy_protocol":                schema.BoolAttribute{MarkdownDescription: "Tells the targets each client's address with the PROXY protocol, version 2. The software on them must expect it. `false` by default.", Optional: true, Computed: true, Default: booldefault.StaticBool(false)},
		},
	}
}

func (r *targetGroupResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var m targetGroupModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	g, err := r.Client.TargetGroups.Create(ctx, datadack.TargetGroupCreate{Name: m.Name.ValueString(), VPCID: m.VPCID.ValueString(), Protocol: m.Protocol.ValueString(), Port: int(m.Port.ValueInt64()), TargetGroupSettings: m.settings()})
	if err != nil {
		fw.AddError(&resp.Diagnostics, "create the target group", err)
		return
	}
	m.from(g)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *targetGroupResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var m targetGroupModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	g, err := r.Client.TargetGroups.Get(ctx, m.ID.ValueString())
	if datadack.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		fw.AddError(&resp.Diagnostics, "read the target group", err)
		return
	}
	m.from(g)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *targetGroupResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var m targetGroupModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	g, err := r.Client.TargetGroups.Update(ctx, m.ID.ValueString(), m.Name.ValueString(), m.settings())
	if err != nil {
		fw.AddError(&resp.Diagnostics, "update the target group", err)
		return
	}
	m.from(g)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *targetGroupResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var m targetGroupModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.Client.TargetGroups.Delete(ctx, m.ID.ValueString()); err != nil {
		fw.AddError(&resp.Diagnostics, "delete the target group", err)
	}
}

func (*targetGroupResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
