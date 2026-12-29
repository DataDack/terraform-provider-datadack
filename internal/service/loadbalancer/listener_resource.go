package loadbalancer

import (
	"context"
	"fmt"

	datadack "github.com/DataDack/datadack-go"
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	fw "github.com/DataDack/terraform-provider-datadack/internal/framework"
)

type listenerResource struct{ fw.WithClient }

// NewListener is the datadack_load_balancer_listener resource.
func NewListener() resource.Resource { return &listenerResource{} }

var (
	_ fw.Resource                         = (*listenerResource)(nil)
	_ resource.ResourceWithValidateConfig = (*listenerResource)(nil)
)

type listenerModel struct {
	ID             types.String `tfsdk:"id"`
	LoadBalancerID types.String `tfsdk:"load_balancer_id"`
	Protocol       types.String `tfsdk:"protocol"`
	Port           types.Int64  `tfsdk:"port"`
	TargetGroupID  types.String `tfsdk:"target_group_id"`
	CertificateID  types.String `tfsdk:"certificate_id"`
}

func (m *listenerModel) from(l *datadack.Listener) {
	m.ID = types.StringValue(l.ID)
	m.Protocol = types.StringValue(l.Protocol)
	m.Port = types.Int64Value(int64(l.Port))
	m.TargetGroupID = types.StringValue(l.TargetGroupID)
	m.CertificateID = fw.OptionalString(l.CertificateID)
}

func listenerName(l datadack.Listener) string { return fmt.Sprintf("%s:%d", l.Protocol, l.Port) }

func (*listenerResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_load_balancer_listener"
}

func (*listenerResource) Updatable() []string { return []string{"target_group_id", "certificate_id"} }

func (*listenerResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "A port that a `datadack_load_balancer` answers on.",
		Attributes: map[string]schema.Attribute{
			"id":               fw.ID(),
			"load_balancer_id": fw.Fixed("The load balancer."),
			"protocol": fw.Fixed("`HTTP` or `HTTPS` on an `application` load balancer, `TCP` or `TLS` on a `network` one.",
				stringvalidator.OneOf(datadack.ProtocolHTTP, datadack.ProtocolHTTPS, datadack.ProtocolTCP, datadack.ProtocolTLS)),
			"port":            fw.FixedInt("The port, 1 to 65535. Each can be used once on a load balancer.", int64validator.Between(1, 65535)),
			"target_group_id": schema.StringAttribute{MarkdownDescription: "The target group that gets the traffic, except what a `datadack_load_balancer_listener_rule` sends elsewhere.", Required: true},
			"certificate_id":  schema.StringAttribute{MarkdownDescription: "The certificate of an `HTTPS` or `TLS` listener, which needs one.", Optional: true, Validators: []validator.String{stringvalidator.LengthAtLeast(1)}},
		},
	}
}

func (*listenerResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var m listenerModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() || m.Protocol.IsUnknown() || m.CertificateID.IsUnknown() {
		return
	}
	p := m.Protocol.ValueString()
	switch secure := p == datadack.ProtocolHTTPS || p == datadack.ProtocolTLS; {
	case secure && m.CertificateID.IsNull():
		resp.Diagnostics.AddAttributeError(path.Root("certificate_id"), "The certificate is missing", "An "+p+" listener needs certificate_id.")
	case !secure && !m.CertificateID.IsNull():
		resp.Diagnostics.AddAttributeError(path.Root("certificate_id"), "The certificate is not used", "An "+p+" listener has no certificate. Use HTTPS or TLS.")
	}
}

func (r *listenerResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var m listenerModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	l, err := r.Client.LoadBalancers.CreateListener(ctx, m.LoadBalancerID.ValueString(), datadack.ListenerCreate{Protocol: m.Protocol.ValueString(), Port: int(m.Port.ValueInt64()),
		TargetGroupID: m.TargetGroupID.ValueString(), CertificateID: m.CertificateID.ValueString()})
	if err != nil {
		fw.AddError(&resp.Diagnostics, "create the listener", err)
		return
	}
	m.from(l)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *listenerResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var m listenerModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	l, err := r.Client.LoadBalancers.GetListener(ctx, m.LoadBalancerID.ValueString(), m.ID.ValueString())
	if datadack.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		fw.AddError(&resp.Diagnostics, "read the listener", err)
		return
	}
	m.from(l)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *listenerResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var m listenerModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	l, err := r.Client.LoadBalancers.UpdateListener(ctx, m.LoadBalancerID.ValueString(), m.ID.ValueString(),
		datadack.ListenerUpdate{TargetGroupID: m.TargetGroupID.ValueString(), CertificateID: m.CertificateID.ValueString()})
	if err != nil {
		fw.AddError(&resp.Diagnostics, "update the listener", err)
		return
	}
	m.from(l)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *listenerResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var m listenerModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	lb, id := m.LoadBalancerID.ValueString(), m.ID.ValueString()
	if !fw.Empty(ctx, &resp.Diagnostics, "listener", id, func(ctx context.Context, id string) ([]datadack.Content, error) {
		rows, err := r.Client.LoadBalancers.Rules(ctx, lb, id)
		var out []datadack.Content
		for _, l := range rows {
			out = append(out, datadack.Content{Kind: "rule", ID: l.ID, Name: fmt.Sprintf("priority %d", l.Priority)})
		}
		return out, err
	}) {
		return
	}
	if err := r.Client.LoadBalancers.DeleteListener(ctx, lb, id); err != nil {
		fw.AddError(&resp.Diagnostics, "delete the listener", err)
	}
}

func (*listenerResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	fw.ImportParts(ctx, req, resp, "load_balancer_id", "id")
}
