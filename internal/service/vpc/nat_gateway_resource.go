package vpc

import (
	"context"

	datadack "github.com/DataDack/datadack-go"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	fw "github.com/DataDack/terraform-provider-datadack/internal/framework"
)

type natGatewayResource struct{ fw.WithClient }

// NewNATGateway is the datadack_nat_gateway resource.
func NewNATGateway() resource.Resource { return &natGatewayResource{} }

var (
	_ fw.Resource                         = (*natGatewayResource)(nil)
	_ resource.ResourceWithValidateConfig = (*natGatewayResource)(nil)
)

type natGatewayModel struct {
	ID           types.String   `tfsdk:"id"`
	Name         types.String   `tfsdk:"name"`
	SubnetID     types.String   `tfsdk:"subnet_id"`
	Connectivity types.String   `tfsdk:"connectivity"`
	StaticIPID   types.String   `tfsdk:"static_ip_id"`
	Enabled      types.Bool     `tfsdk:"enabled"`
	PublicIP     types.String   `tfsdk:"public_ip"`
	VPCID        types.String   `tfsdk:"vpc_id"`
	Timeouts     timeouts.Value `tfsdk:"timeouts"`
}

func (m *natGatewayModel) from(v *datadack.NATGateway) {
	m.ID, m.Name, m.SubnetID, m.VPCID = types.StringValue(v.ID), types.StringValue(v.Name), types.StringValue(v.SubnetID), types.StringValue(v.VPCID)
	m.Connectivity, m.Enabled = types.StringValue(v.Connectivity), types.BoolValue(v.Enabled)
	m.StaticIPID, m.PublicIP = fw.OptionalString(v.StaticIPID), fw.OptionalString(v.PublicIP)
}

func (*natGatewayResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_nat_gateway"
}

func (*natGatewayResource) Updatable() []string { return []string{"name", "enabled", "timeouts"} }

func (*natGatewayResource) Schema(ctx context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Lets VMs without a public address reach the internet, while nothing there can reach them. " +
			"A subnet uses it when its `datadack_route_table` has a `datadack_route` for `0.0.0.0/0` to it.\n\n" +
			"A NAT gateway is billed for every hour it exists, also while `enabled` is false. A `datadack_static_ip` that it uses is billed on top.",
		Attributes: map[string]schema.Attribute{
			"id":        fw.ID(),
			"name":      fw.RequiredName("NAT gateway"),
			"subnet_id": fw.Fixed("The subnet it is in. Use another one than those that send their traffic through it."),
			"connectivity": schema.StringAttribute{
				MarkdownDescription: "`public`, the default, for a gateway with a public address, or `private` for one without. Changing it replaces the resource.",
				Optional:            true, Computed: true, Default: stringdefault.StaticString(datadack.NATPublic),
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
				Validators:    []validator.String{stringvalidator.OneOf(datadack.NATPublic, datadack.NATPrivate)},
			},
			"static_ip_id": fw.OptionalFixed("The `datadack_static_ip` that its traffic leaves from. It must be free. When left out, DataDack takes a new address and gives it back with the gateway."),
			"enabled": schema.BoolAttribute{
				MarkdownDescription: "Whether it passes traffic on. True by default. DataDack turns it off when the account cannot pay for it.",
				Optional:            true, Computed: true, Default: booldefault.StaticBool(true),
			},
			"public_ip": fw.Computed("The address that its traffic leaves from."),
			"vpc_id":    fw.Computed("The subnet's VPC."),
			"timeouts":  fw.Timeouts(ctx),
		},
	}
}

func (*natGatewayResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var m natGatewayModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &m)...)
	if m.Connectivity.ValueString() == datadack.NATPrivate && !m.StaticIPID.IsNull() {
		resp.Diagnostics.AddAttributeError(path.Root("static_ip_id"), "A private NAT gateway has no public address", "Leave out static_ip_id, or make the gateway public.")
	}
}

func (r *natGatewayResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var m natGatewayModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := fw.Limit(ctx, &resp.Diagnostics, fw.CreateTimeout, m.Timeouts.Create)
	defer cancel()
	enabled := m.Enabled
	v, err := r.Client.NATGateways.Create(ctx, datadack.NATGatewayCreate{Name: m.Name.ValueString(), SubnetID: m.SubnetID.ValueString(),
		Connectivity: m.Connectivity.ValueString(), StaticIPID: m.StaticIPID.ValueString()})
	if err != nil {
		fw.AddError(&resp.Diagnostics, "create the NAT gateway", err)
		return
	}
	m.from(v)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
	v, err = r.Client.NATGateways.WaitAvailable(ctx, v.ID)
	if err == nil && !enabled.ValueBool() {
		v, err = r.Client.NATGateways.Update(ctx, v.ID, datadack.NATGatewayUpdate{Enabled: enabled.ValueBoolPointer()})
	}
	if err != nil {
		fw.AddError(&resp.Diagnostics, "create the NAT gateway", err)
		return
	}
	m.from(v)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *natGatewayResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var m natGatewayModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	v, err := r.Client.NATGateways.Get(ctx, m.ID.ValueString())
	if datadack.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		fw.AddError(&resp.Diagnostics, "read the NAT gateway", err)
		return
	}
	m.from(v)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *natGatewayResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var m natGatewayModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	v, err := r.Client.NATGateways.Update(ctx, m.ID.ValueString(), datadack.NATGatewayUpdate{Name: m.Name.ValueString(), Enabled: m.Enabled.ValueBoolPointer()})
	if err != nil {
		fw.AddError(&resp.Diagnostics, "update the NAT gateway", err)
		return
	}
	m.from(v)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *natGatewayResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var m natGatewayModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := fw.Limit(ctx, &resp.Diagnostics, fw.DeleteTimeout, m.Timeouts.Delete)
	defer cancel()
	err := r.Client.NATGateways.Delete(ctx, m.ID.ValueString())
	if err == nil {
		err = r.Client.NATGateways.WaitGone(ctx, m.ID.ValueString())
	}
	if err != nil {
		fw.AddError(&resp.Diagnostics, "delete the NAT gateway", err)
	}
}

func (*natGatewayResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
