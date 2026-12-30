package vpc

import (
	"context"

	datadack "github.com/DataDack/datadack-go"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/setplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	fw "github.com/DataDack/terraform-provider-datadack/internal/framework"
)

type interfaceResource struct{ fw.WithClient }

// NewNetworkInterface is the datadack_network_interface resource.
func NewNetworkInterface() resource.Resource { return &interfaceResource{} }

var _ fw.Resource = (*interfaceResource)(nil)

func (*interfaceResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_network_interface"
}

func (*interfaceResource) Updatable() []string { return []string{"name", "description"} }

func (r *interfaceResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var m interfaceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	v, err := r.Client.NetworkInterfaces.Get(ctx, m.ID.ValueString())
	if datadack.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		fw.AddError(&resp.Diagnostics, "read the network interface", err)
		return
	}
	m.from(v)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *interfaceResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var m interfaceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id := m.ID.ValueString()
	v, err := r.Client.NetworkInterfaces.Get(ctx, id)
	if datadack.IsNotFound(err) {
		return
	}
	if err == nil && v.VMID != "" {
		resp.Diagnostics.AddError("The network interface is in use", "It is attached to the VM "+v.VMID+", and Terraform did not attach it there. Detach it in the console first.")
		return
	}
	if err == nil {
		err = r.Client.NetworkInterfaces.Delete(ctx, id)
	}
	if err != nil {
		fw.AddError(&resp.Diagnostics, "delete the network interface", err)
	}
}

func (*interfaceResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

type interfaceModel struct {
	ID               types.String `tfsdk:"id"`
	Name             types.String `tfsdk:"name"`
	Description      types.String `tfsdk:"description"`
	SubnetID         types.String `tfsdk:"subnet_id"`
	PrivateIP        types.String `tfsdk:"private_ip"`
	SecurityGroupIDs types.Set    `tfsdk:"security_group_ids"`
	VPCID            types.String `tfsdk:"vpc_id"`
	MACAddress       types.String `tfsdk:"mac_address"`
}

func (m *interfaceModel) from(v *datadack.NetworkInterface) {
	m.ID, m.Name, m.Description = types.StringValue(v.ID), types.StringValue(v.Name), fw.OptionalString(v.Description)
	m.SubnetID, m.PrivateIP, m.SecurityGroupIDs = types.StringValue(v.SubnetID), types.StringValue(v.PrivateIP), fw.SetOf(v.SecurityGroupIDs)
	m.VPCID, m.MACAddress = types.StringValue(v.VPCID), types.StringValue(v.MACAddress)
}

func (*interfaceResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "A network interface with a private address of its own, for a VM that needs a second one or for an address that moves from one VM to another. " +
			"`datadack_network_interface_attachment` puts it on a VM. The interface that every VM comes with is not one of these.",
		Attributes: map[string]schema.Attribute{
			"id":          fw.ID(),
			"name":        fw.Name("network interface"),
			"description": fw.Description("network interface"),
			"subnet_id":   fw.Fixed("The subnet it is in."),
			"private_ip":  fw.OptionalFixed("Its address in the subnet. DataDack picks a free one when left out.", fw.IPv4Address()),
			"security_group_ids": schema.SetAttribute{MarkdownDescription: "Security groups of the VPC. Changing it replaces the resource.", ElementType: types.StringType, Optional: true,
				PlanModifiers: []planmodifier.Set{setplanmodifier.RequiresReplace()}, Validators: []validator.Set{setvalidator.SizeAtLeast(1)}},
			"vpc_id":      fw.Computed("The subnet's VPC."),
			"mac_address": fw.Computed("The hardware address."),
		},
	}
}

func (r *interfaceResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var m interfaceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	v, err := r.Client.NetworkInterfaces.Create(ctx, datadack.NetworkInterfaceCreate{Name: m.Name.ValueString(), Description: m.Description.ValueString(),
		SubnetID: m.SubnetID.ValueString(), PrivateIP: m.PrivateIP.ValueString(), SecurityGroupIDs: fw.Strings(m.SecurityGroupIDs)})
	if err != nil {
		fw.AddError(&resp.Diagnostics, "create the network interface", err)
		return
	}
	m.from(v)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *interfaceResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var m interfaceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	v, err := r.Client.NetworkInterfaces.Update(ctx, m.ID.ValueString(), datadack.NetworkInterfaceUpdate{Name: m.Name.ValueString(), Description: m.Description.ValueString()})
	if err != nil {
		fw.AddError(&resp.Diagnostics, "update the network interface", err)
		return
	}
	m.from(v)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}
