package vpc

import (
	"context"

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

type aclRuleResource struct{ fw.WithClient }

// NewNetworkACLRule is the datadack_network_acl_rule resource.
func NewNetworkACLRule() resource.Resource { return &aclRuleResource{} }

var _ fw.Resource = (*aclRuleResource)(nil)

func (*aclRuleResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_network_acl_rule"
}

func (*aclRuleResource) Updatable() []string { return nil }

func (r *aclRuleResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var m aclRuleModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	v, err := r.Client.NetworkACLs.GetRule(ctx, m.ACLID.ValueString(), m.ID.ValueString())
	if datadack.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		fw.AddError(&resp.Diagnostics, "read the rule", err)
		return
	}
	m.from(v)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *aclRuleResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var m aclRuleModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.Client.NetworkACLs.DeleteRule(ctx, m.ACLID.ValueString(), m.ID.ValueString()); err != nil {
		fw.AddError(&resp.Diagnostics, "delete the rule", err)
	}
}

func (*aclRuleResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	fw.ImportParts(ctx, req, resp, "network_acl_id", "id")
}

// Update is never called: every field replaces the rule.
func (*aclRuleResource) Update(context.Context, resource.UpdateRequest, *resource.UpdateResponse) {
}

type aclRuleModel struct {
	ID        types.String `tfsdk:"id"`
	ACLID     types.String `tfsdk:"network_acl_id"`
	Number    types.Int64  `tfsdk:"rule_number"`
	Direction types.String `tfsdk:"direction"`
	Action    types.String `tfsdk:"action"`
	CIDR      types.String `tfsdk:"cidr"`
	Protocol  types.String `tfsdk:"protocol"`
	FromPort  types.Int64  `tfsdk:"from_port"`
	ToPort    types.Int64  `tfsdk:"to_port"`
}

func (m *aclRuleModel) from(v *datadack.NetworkACLRule) {
	m.ID, m.ACLID, m.Number = types.StringValue(v.ID), types.StringValue(v.NetworkACLID), types.Int64Value(int64(v.Number))
	m.Direction, m.Action = types.StringValue(v.Direction), types.StringValue(v.Action)
	m.CIDR, m.Protocol = types.StringValue(v.CIDR), types.StringValue(v.Protocol)
	m.FromPort, m.ToPort = fw.OptionalInt(v.PortFrom), fw.OptionalInt(v.PortTo)
}

func (*aclRuleResource) ConfigValidators(context.Context) []resource.ConfigValidator {
	return []resource.ConfigValidator{aclPorts{}}
}

// aclPorts checks how the ports and the protocol go together.
type aclPorts struct{}

func (aclPorts) Description(context.Context) string { return "ports are for tcp and udp" }

func (p aclPorts) MarkdownDescription(ctx context.Context) string { return p.Description(ctx) }

func (aclPorts) ValidateResource(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var m aclRuleModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() || m.FromPort.IsNull() || m.FromPort.IsUnknown() || m.ToPort.IsUnknown() || m.Protocol.IsUnknown() {
		return
	}
	if p := m.Protocol.ValueString(); p != "tcp" && p != "udp" {
		resp.Diagnostics.AddAttributeError(path.Root("from_port"), "Ports need a protocol that has them", "Only rules for `tcp` and `udp` can name ports.")
	} else if m.ToPort.ValueInt64() < m.FromPort.ValueInt64() {
		resp.Diagnostics.AddAttributeError(path.Root("to_port"), "Not a range of ports", "to_port must not be below from_port.")
	}
}

func (*aclRuleResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	port := func(description, other string) schema.Int64Attribute {
		return schema.Int64Attribute{MarkdownDescription: description + " Changing it replaces the resource.", Optional: true,
			PlanModifiers: []planmodifier.Int64{int64planmodifier.RequiresReplace()},
			Validators:    []validator.Int64{int64validator.Between(1, 65535), int64validator.AlsoRequires(path.MatchRoot(other))}}
	}
	resp.Schema = schema.Schema{
		MarkdownDescription: "One numbered rule of a `datadack_network_acl`. The rules of a direction are checked from the lowest number up, and the first that matches decides. " +
			"An ACL can have 40 rules. DataDack cannot change a rule, so any change deletes it and makes a new one; it is missing for a moment in between.",
		Attributes: map[string]schema.Attribute{
			"id":             fw.ID(),
			"network_acl_id": fw.Fixed("The network ACL."),
			"rule_number":    fw.FixedInt("The place in the order, 1 to 32766. Leave gaps, such as 100 and 200, to have room for more.", int64validator.Between(1, 32766)),
			"direction":      fw.Fixed("`inbound` for traffic into the subnet, `outbound` for traffic out of it.", stringvalidator.OneOf(datadack.Inbound, datadack.Outbound)),
			"action":         fw.Fixed("`allow` or `deny`.", stringvalidator.OneOf(datadack.ActionAllow, datadack.ActionDeny)),
			"cidr":           fw.Fixed("The IPv4 range on the other side, such as `0.0.0.0/0`.", fw.IPv4CIDR()),
			"protocol": schema.StringAttribute{MarkdownDescription: "`tcp`, `udp`, `icmp` or `all`, which is the default. Changing it replaces the resource.",
				Optional: true, Computed: true, Default: stringdefault.StaticString("all"),
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()}, Validators: []validator.String{stringvalidator.OneOf("tcp", "udp", "icmp", "all")}},
			"from_port": port("The first port of a `tcp` or `udp` rule. All ports when left out.", "to_port"),
			"to_port":   port("The last port. The same as `from_port` for one port.", "from_port"),
		},
	}
}

func (r *aclRuleResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var m aclRuleModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	v, err := r.Client.NetworkACLs.AddRule(ctx, m.ACLID.ValueString(), datadack.NetworkACLRuleInput{
		Number: int(m.Number.ValueInt64()), Direction: m.Direction.ValueString(), Action: m.Action.ValueString(), CIDR: m.CIDR.ValueString(),
		Protocol: m.Protocol.ValueString(), PortFrom: int(m.FromPort.ValueInt64()), PortTo: int(m.ToPort.ValueInt64())})
	if err != nil {
		fw.AddError(&resp.Diagnostics, "add the rule", err)
		return
	}
	m.from(v)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}
