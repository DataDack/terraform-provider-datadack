package vpn

import (
	"context"
	"regexp"

	datadack "github.com/DataDack/datadack-go"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	fw "github.com/DataDack/terraform-provider-datadack/internal/framework"
)

type userResource struct{ fw.WithClient }

// NewUser is the datadack_vpn_user resource.
func NewUser() resource.Resource { return &userResource{} }

var _ fw.Resource = (*userResource)(nil)

type userModel struct {
	ID              types.String `tfsdk:"id"`
	GatewayID       types.String `tfsdk:"vpn_gateway_id"`
	Name            types.String `tfsdk:"name"`
	PublicKey       types.String `tfsdk:"public_key"`
	InternetRouting types.String `tfsdk:"internet_routing"`
	Address         types.String `tfsdk:"address"`
	Configuration   types.String `tfsdk:"configuration"`
}

// read fills the model from the user and its file.
func (r *userResource) read(ctx context.Context, m *userModel, v *datadack.VPNUser) error {
	m.ID, m.GatewayID, m.Name = types.StringValue(v.ID), types.StringValue(v.GatewayID), types.StringValue(v.Name)
	m.PublicKey, m.Address, m.InternetRouting = fw.OptionalString(v.PublicKey), fw.OptionalString(v.Address), types.StringValue(v.InternetRouting())
	if m.Configuration.IsUnknown() {
		m.Configuration = types.StringNull()
	}
	file, err := r.Client.VPNs.UserConfiguration(ctx, v.GatewayID, v.ID)
	if datadack.IsConflict(err) {
		return nil // the gateway is being set up or deleted, so there is no file now
	}
	if err == nil {
		m.Configuration = types.StringValue(file)
	}
	return err
}

func (*userResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_vpn_user"
}

func (*userResource) Updatable() []string { return []string{"internet_routing"} }

func (*userResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "One device that may connect to a `wireguard` or `openvpn` `datadack_vpn_gateway`. Destroying it takes its access away.\n\n" +
			"The `configuration` holds the device's private key and is kept in the state, so keep the state as safe as a password. " +
			"With WireGuard you can set `public_key` instead: the private key then never leaves the device.",
		Attributes: map[string]schema.Attribute{
			"id":             fw.ID(),
			"vpn_gateway_id": fw.Fixed("The VPN gateway."),
			"name":           fw.Fixed("The user's name, 1 to 64 characters.", stringvalidator.LengthBetween(1, 64)),
			"public_key": fw.OptionalFixed("The device's own WireGuard public key. DataDack makes a pair of keys when it is left out.",
				stringvalidator.RegexMatches(regexp.MustCompile(`^[A-Za-z0-9+/]{43}=$`), "must be a WireGuard public key, 44 characters that end in =")),
			"internet_routing": schema.StringAttribute{
				MarkdownDescription: "`on` to send all of the device's traffic through the VPN, `off` for only what is for the VPC, or `inherit`, the default, to do as the gateway does. " +
					"The device needs its `configuration` again after a change.",
				Optional: true, Computed: true, Default: stringdefault.StaticString(datadack.InternetInherit),
				Validators: []validator.String{stringvalidator.OneOf(datadack.InternetOn, datadack.InternetOff, datadack.InternetInherit)},
			},
			"address": fw.Computed("The device's address in the VPN."),
			"configuration": schema.StringAttribute{
				MarkdownDescription: "The file to open in the WireGuard or OpenVPN app. When you gave a `public_key`, put the private key into it.",
				Computed:            true, Sensitive: true,
			},
		},
	}
}

func (r *userResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var m userModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	gateway := m.GatewayID.ValueString()
	key := m.PublicKey.ValueString()
	if key != "" {
		// The API would ignore the key.
		g, err := r.Client.VPNs.GetGateway(ctx, gateway)
		if err != nil {
			fw.AddError(&resp.Diagnostics, "read the VPN gateway", err)
			return
		}
		if g.Type != datadack.VPNWireGuard {
			resp.Diagnostics.AddAttributeError(path.Root("public_key"), "Only WireGuard users have a public key", "The VPN gateway "+g.Name+" is of the type "+g.Type+". Leave out public_key.")
			return
		}
	}
	v, err := r.Client.VPNs.CreateUser(ctx, gateway, datadack.VPNUserCreate{Name: m.Name.ValueString(), PublicKey: key, InternetRouting: m.InternetRouting.ValueString()})
	if err != nil {
		fw.AddError(&resp.Diagnostics, "add the VPN user", err)
		return
	}
	if err := r.read(ctx, &m, v); err != nil {
		fw.AddError(&resp.Diagnostics, "read the VPN user's configuration", err)
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *userResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var m userModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	v, err := r.Client.VPNs.GetUser(ctx, m.GatewayID.ValueString(), m.ID.ValueString())
	if datadack.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err == nil {
		err = r.read(ctx, &m, v)
	}
	if err != nil {
		fw.AddError(&resp.Diagnostics, "read the VPN user", err)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *userResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var m userModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	v, err := r.Client.VPNs.SetUserInternetRouting(ctx, m.GatewayID.ValueString(), m.ID.ValueString(), m.InternetRouting.ValueString())
	if err == nil {
		err = r.read(ctx, &m, v)
	}
	if err != nil {
		fw.AddError(&resp.Diagnostics, "change the VPN user", err)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *userResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var m userModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.Client.VPNs.DeleteUser(ctx, m.GatewayID.ValueString(), m.ID.ValueString()); err != nil {
		fw.AddError(&resp.Diagnostics, "take the VPN user's access away", err)
	}
}

func (*userResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	fw.ImportParts(ctx, req, resp, "vpn_gateway_id", "id")
}
