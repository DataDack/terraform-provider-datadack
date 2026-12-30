package vpn

import (
	"context"

	datadack "github.com/DataDack/datadack-go"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	fw "github.com/DataDack/terraform-provider-datadack/internal/framework"
)

type customerGatewayResource struct{ fw.WithClient }

// NewCustomerGateway is the datadack_customer_gateway resource.
func NewCustomerGateway() resource.Resource { return &customerGatewayResource{} }

var _ fw.Resource = (*customerGatewayResource)(nil)

type customerGatewayModel struct {
	ID       types.String `tfsdk:"id"`
	Name     types.String `tfsdk:"name"`
	PublicIP types.String `tfsdk:"public_ip"`
	BGPASN   types.Int64  `tfsdk:"bgp_asn"`
}

func (m *customerGatewayModel) from(v *datadack.CustomerGateway) {
	m.ID, m.Name, m.PublicIP, m.BGPASN = types.StringValue(v.ID), types.StringValue(v.Name), types.StringValue(v.PublicIP), fw.OptionalInt(int(v.BGPASN))
}

func (*customerGatewayResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_customer_gateway"
}

func (*customerGatewayResource) Updatable() []string { return []string{"name"} }

func (*customerGatewayResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Tells DataDack about your own router or firewall at the other end of a `datadack_vpn_connection`. It changes nothing on the device.",
		Attributes: map[string]schema.Attribute{
			"id":        fw.ID(),
			"name":      fw.RequiredName("customer gateway"),
			"public_ip": fw.Fixed("The device's public address.", fw.IPv4Address()),
			"bgp_asn": schema.Int64Attribute{MarkdownDescription: "The device's AS number. Only connections with BGP routing need it. Changing it replaces the resource.",
				Optional: true, PlanModifiers: []planmodifier.Int64{int64planmodifier.RequiresReplace()}, Validators: asn},
		},
	}
}

func (r *customerGatewayResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var m customerGatewayModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	v, err := r.Client.VPNs.CreateCustomerGateway(ctx, datadack.CustomerGatewayCreate{Name: m.Name.ValueString(), PublicIP: m.PublicIP.ValueString(), BGPASN: m.BGPASN.ValueInt64()})
	if err != nil {
		fw.AddError(&resp.Diagnostics, "create the customer gateway", err)
		return
	}
	m.from(v)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *customerGatewayResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var m customerGatewayModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	v, err := r.Client.VPNs.GetCustomerGateway(ctx, m.ID.ValueString())
	if datadack.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		fw.AddError(&resp.Diagnostics, "read the customer gateway", err)
		return
	}
	m.from(v)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *customerGatewayResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var m customerGatewayModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	v, err := r.Client.VPNs.RenameCustomerGateway(ctx, m.ID.ValueString(), m.Name.ValueString())
	if err != nil {
		fw.AddError(&resp.Diagnostics, "rename the customer gateway", err)
		return
	}
	m.from(v)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *customerGatewayResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var m customerGatewayModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.Client.VPNs.DeleteCustomerGateway(ctx, m.ID.ValueString()); err != nil {
		fw.AddError(&resp.Diagnostics, "delete the customer gateway", err)
	}
}

func (*customerGatewayResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
