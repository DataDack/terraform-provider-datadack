package firewall

import (
	"context"
	"errors"
	"fmt"
	"strings"

	datadack "github.com/DataDack/datadack-go"
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/resourcevalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	fw "github.com/DataDack/terraform-provider-datadack/internal/framework"
)

type ruleResource struct{ fw.WithClient }

// NewSecurityGroupRule is the datadack_security_group_rule resource.
func NewSecurityGroupRule() resource.Resource { return &ruleResource{} }

var (
	_ fw.Resource                           = (*ruleResource)(nil)
	_ resource.ResourceWithConfigValidators = (*ruleResource)(nil)
	_ resource.ResourceWithValidateConfig   = (*ruleResource)(nil)
)

type ruleModel struct {
	ID              types.String `tfsdk:"id"`
	SecurityGroupID types.String `tfsdk:"security_group_id"`
	Direction       types.String `tfsdk:"direction"`
	Protocol        types.String `tfsdk:"protocol"`
	FromPort        types.Int64  `tfsdk:"from_port"`
	ToPort          types.Int64  `tfsdk:"to_port"`
	ICMPType        types.Int64  `tfsdk:"icmp_type"`
	CIDR            types.String `tfsdk:"cidr"`
	PeerGroupID     types.String `tfsdk:"referenced_security_group_id"`
	IPSetID         types.String `tfsdk:"ip_set_id"`
	Action          types.String `tfsdk:"action"`
	Description     types.String `tfsdk:"description"`
}

func (m *ruleModel) from(v *datadack.SecurityGroupRule) {
	m.ID = types.StringValue(v.ID)
	m.SecurityGroupID = types.StringValue(v.SecurityGroupID)
	m.Direction = types.StringValue(v.Direction)
	m.Protocol = types.StringValue(v.Protocol)
	m.FromPort, m.ToPort, m.ICMPType = types.Int64Null(), types.Int64Null(), types.Int64Null()
	if v.Ports != nil && v.Ports.From != nil && v.Ports.To != nil {
		m.FromPort, m.ToPort = types.Int64Value(int64(*v.Ports.From)), types.Int64Value(int64(*v.Ports.To))
	}
	if v.ICMPType != nil && *v.ICMPType >= 0 { // the API writes -1 for every type
		m.ICMPType = types.Int64Value(int64(*v.ICMPType))
	}
	m.CIDR, m.PeerGroupID, m.IPSetID = types.StringNull(), types.StringNull(), types.StringNull()
	switch v.Peer.Type {
	case datadack.PeerSecurityGroup:
		m.PeerGroupID = types.StringValue(v.Peer.SecurityGroupID)
	case datadack.PeerIPSet:
		m.IPSetID = types.StringValue(v.Peer.IPSetID)
	default:
		m.CIDR = types.StringValue(v.Peer.CIDR)
	}
	m.Action = types.StringValue(v.Action)
	m.Description = types.StringValue(v.Description)
}

func (m *ruleModel) input() datadack.SecurityGroupRuleInput {
	in := datadack.SecurityGroupRuleInput{Direction: m.Direction.ValueString(), Protocol: m.Protocol.ValueString(),
		Action: m.Action.ValueString(), Description: m.Description.ValueString(),
		Peer: datadack.Peer{Type: datadack.PeerCIDR, CIDR: m.CIDR.ValueString()}}
	if !m.FromPort.IsNull() {
		from, to := int(m.FromPort.ValueInt64()), int(m.ToPort.ValueInt64())
		in.Ports = &datadack.PortRange{From: &from, To: &to}
	}
	if !m.ICMPType.IsNull() {
		t := int(m.ICMPType.ValueInt64())
		in.ICMPType = &t
	}
	switch {
	case !m.PeerGroupID.IsNull():
		in.Peer = datadack.Peer{Type: datadack.PeerSecurityGroup, SecurityGroupID: m.PeerGroupID.ValueString()}
	case !m.IPSetID.IsNull():
		in.Peer = datadack.Peer{Type: datadack.PeerIPSet, IPSetID: m.IPSetID.ValueString()}
	}
	return in
}

func (*ruleResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_security_group_rule"
}

func (*ruleResource) Updatable() []string {
	return []string{"direction", "protocol", "from_port", "to_port", "icmp_type", "cidr", "referenced_security_group_id",
		"ip_set_id", "action", "description"}
}

func (*ruleResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "One rule of a security group. The other side of the traffic is exactly one of `cidr`, " +
			"`referenced_security_group_id` and `ip_set_id`: where an inbound rule's traffic comes from, or where an outbound rule's goes to.",
		Attributes: map[string]schema.Attribute{
			"id":                fw.ID(),
			"security_group_id": fw.Fixed("The group the rule is in."),
			"direction": schema.StringAttribute{
				MarkdownDescription: "`inbound` or `outbound`.",
				Required:            true,
				Validators:          []validator.String{stringvalidator.OneOf(datadack.Inbound, datadack.Outbound)},
			},
			"protocol": schema.StringAttribute{
				MarkdownDescription: "`tcp`, `udp`, `icmp`, `icmpv6` or `all`.",
				Required:            true,
				Validators:          []validator.String{stringvalidator.OneOf("tcp", "udp", "icmp", "icmpv6", "all")},
			},
			"from_port": schema.Int64Attribute{
				MarkdownDescription: "The first port, for `tcp` and `udp`. Leave out both ports to match every port.",
				Optional:            true,
				Validators:          []validator.Int64{int64validator.Between(0, 65535)},
			},
			"to_port": schema.Int64Attribute{
				MarkdownDescription: "The last port. The same as `from_port` for a single one.",
				Optional:            true,
				Validators:          []validator.Int64{int64validator.Between(0, 65535)},
			},
			"icmp_type": schema.Int64Attribute{
				MarkdownDescription: "The ICMP type, for `icmp` and `icmpv6`, such as 8 for ping. Leave it out to match every type.",
				Optional:            true,
				Validators:          []validator.Int64{int64validator.Between(0, 255)},
			},
			"cidr": schema.StringAttribute{
				MarkdownDescription: "A network, such as `203.0.113.0/24`, or `0.0.0.0/0` for everywhere.",
				Optional:            true,
				Validators:          []validator.String{fw.CIDR()},
			},
			"referenced_security_group_id": schema.StringAttribute{
				MarkdownDescription: "A security group of the same VPC: the rule matches what that group is attached to. It may be the rule's own group.",
				Optional:            true,
			},
			"ip_set_id": schema.StringAttribute{
				MarkdownDescription: "An IP set, a saved list of networks.",
				Optional:            true,
			},
			"action": schema.StringAttribute{
				MarkdownDescription: "`allow` or `deny`. `allow` by default.",
				Optional:            true, Computed: true,
				Default:    stringdefault.StaticString(datadack.ActionAllow),
				Validators: []validator.String{stringvalidator.OneOf(datadack.ActionAllow, datadack.ActionDeny)},
			},
			"description": schema.StringAttribute{
				MarkdownDescription: "What the rule is for.",
				Optional:            true, Computed: true,
				Default: stringdefault.StaticString(""),
			},
		},
	}
}

func (*ruleResource) ConfigValidators(context.Context) []resource.ConfigValidator {
	return []resource.ConfigValidator{
		resourcevalidator.ExactlyOneOf(path.MatchRoot("cidr"), path.MatchRoot("referenced_security_group_id"), path.MatchRoot("ip_set_id")),
		resourcevalidator.RequiredTogether(path.MatchRoot("from_port"), path.MatchRoot("to_port")),
	}
}

func (*ruleResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var m ruleModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() || m.Protocol.IsUnknown() {
		return
	}
	p := m.Protocol.ValueString()
	if !m.FromPort.IsNull() && p != "tcp" && p != "udp" {
		resp.Diagnostics.AddAttributeError(path.Root("from_port"), "Ports need tcp or udp", fmt.Sprintf("The protocol is %q, which has no ports. Remove from_port and to_port.", p))
	}
	if !m.ICMPType.IsNull() && p != "icmp" && p != "icmpv6" {
		resp.Diagnostics.AddAttributeError(path.Root("icmp_type"), "An ICMP type needs icmp or icmpv6", fmt.Sprintf("The protocol is %q. Remove icmp_type.", p))
	}
	if !m.FromPort.IsUnknown() && !m.ToPort.IsUnknown() && m.ToPort.ValueInt64() < m.FromPort.ValueInt64() && !m.ToPort.IsNull() {
		resp.Diagnostics.AddAttributeError(path.Root("to_port"), "The port range is backwards", "to_port is lower than from_port.")
	}
}

func (r *ruleResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var m ruleModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	v, err := r.Client.SecurityGroups.AddRule(ctx, m.SecurityGroupID.ValueString(), m.input())
	if err != nil {
		ruleError(&resp.Diagnostics, "create the security group rule", m.SecurityGroupID.ValueString(), err)
		return
	}
	m.from(v)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

// ruleError points at the rule that is in the way when the same one exists.
func ruleError(diags *diag.Diagnostics, action, group string, err error) {
	var ae *datadack.Error
	if errors.As(err, &ae) && ae.ExistingRuleID != "" {
		diags.AddError("The security group already has this rule",
			fmt.Sprintf("Two rules of a group cannot match the same traffic. To manage the existing one here, import it with the id\n\n  %s/%s", group, ae.ExistingRuleID))
		return
	}
	fw.AddError(diags, action, err)
}

func (r *ruleResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var m ruleModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	v, err := r.Client.SecurityGroups.GetRule(ctx, m.SecurityGroupID.ValueString(), m.ID.ValueString())
	if datadack.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		fw.AddError(&resp.Diagnostics, "read the security group rule", err)
		return
	}
	m.from(v)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *ruleResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var m ruleModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	v, err := r.Client.SecurityGroups.UpdateRule(ctx, m.SecurityGroupID.ValueString(), m.ID.ValueString(), m.input())
	if err != nil {
		ruleError(&resp.Diagnostics, "update the security group rule", m.SecurityGroupID.ValueString(), err)
		return
	}
	m.from(v)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *ruleResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var m ruleModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.Client.SecurityGroups.DeleteRule(ctx, m.SecurityGroupID.ValueString(), m.ID.ValueString()); err != nil {
		fw.AddError(&resp.Diagnostics, "delete the security group rule", err)
	}
}

func (*ruleResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	group, rule, ok := strings.Cut(req.ID, "/")
	if !ok || group == "" || rule == "" {
		resp.Diagnostics.AddError("Wrong import id", "Import a rule with its group's id and its own: <security_group_id>/<rule_id>")
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("security_group_id"), group)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), rule)...)
}
