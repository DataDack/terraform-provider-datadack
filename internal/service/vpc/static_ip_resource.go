package vpc

import (
	"context"

	datadack "github.com/DataDack/datadack-go"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	fw "github.com/DataDack/terraform-provider-datadack/internal/framework"
)

type staticIPResource struct{ fw.WithClient }

// NewStaticIP is the datadack_static_ip resource.
func NewStaticIP() resource.Resource { return &staticIPResource{} }

var _ fw.Resource = (*staticIPResource)(nil)

type staticIPModel struct {
	ID        types.String `tfsdk:"id"`
	Name      types.String `tfsdk:"name"`
	Region    types.String `tfsdk:"region"`
	IPAddress types.String `tfsdk:"ip_address"`
}

func (m *staticIPModel) from(v *datadack.StaticIP) {
	m.ID = types.StringValue(v.ID)
	m.Name = types.StringValue(v.Name)
	if v.Region != "" { // an address that fits every region has none
		m.Region = types.StringValue(v.Region)
	}
	m.IPAddress = types.StringValue(v.IPAddress)
}

func (*staticIPResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_static_ip"
}

func (*staticIPResource) Updatable() []string { return nil }

func (*staticIPResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "A public IPv4 address that your account keeps until you delete it. Give it to a VM with `datadack_static_ip_attachment`.\n\n" +
			"~> **Static IPs are billed monthly.** The full month is charged from the wallet when the address is created. " +
			"Destroying it gives the address back, and you cannot get the same one again.",
		Attributes: map[string]schema.Attribute{
			"id":         fw.ID(),
			"name":       fw.Fixed("The address's name, 2 to 100 characters.", fw.NameRules()...),
			"region":     fw.Fixed("The region's code, such as `ap-south-3`."),
			"ip_address": fw.Computed("The address."),
		},
	}
}

func (r *staticIPResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var m staticIPModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	v, err := r.Client.StaticIPs.Create(ctx, datadack.StaticIPCreate{
		Name: m.Name.ValueString(), Region: m.Region.ValueString(), BillingCycle: datadack.BillingMonthly,
	})
	if err != nil {
		fw.AddError(&resp.Diagnostics, "create the static IP", err)
		return
	}
	m.from(v)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *staticIPResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var m staticIPModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	v, err := r.Client.StaticIPs.Get(ctx, m.ID.ValueString())
	if datadack.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		fw.AddError(&resp.Diagnostics, "read the static IP", err)
		return
	}
	m.from(v)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

// Update is never called: every field replaces the address.
func (*staticIPResource) Update(context.Context, resource.UpdateRequest, *resource.UpdateResponse) {}

func (r *staticIPResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var m staticIPModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	v, err := r.Client.StaticIPs.Get(ctx, m.ID.ValueString())
	if datadack.IsNotFound(err) {
		return
	}
	// The API would take it off a stopped VM without asking.
	if err == nil && v.AttachedID != "" {
		resp.Diagnostics.AddError("The static IP is in use",
			v.IPAddress+" is attached to a "+v.AttachedType+" ("+v.AttachedID+") that Terraform did not attach it to. Detach it there first.")
		return
	}
	if err == nil {
		err = r.Client.StaticIPs.Delete(ctx, v.ID)
	}
	if err != nil {
		fw.AddError(&resp.Diagnostics, "delete the static IP", err)
	}
}

func (*staticIPResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
