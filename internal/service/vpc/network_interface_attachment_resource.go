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

type interfaceAttachmentResource struct{ fw.WithClient }

// NewNetworkInterfaceAttachment is the datadack_network_interface_attachment
// resource.
func NewNetworkInterfaceAttachment() resource.Resource { return &interfaceAttachmentResource{} }

var _ fw.Resource = (*interfaceAttachmentResource)(nil)

type interfaceAttachmentModel struct {
	ID          types.String `tfsdk:"id"`
	InterfaceID types.String `tfsdk:"network_interface_id"`
	VMID        types.String `tfsdk:"vm_id"`
}

func (*interfaceAttachmentResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_network_interface_attachment"
}

func (*interfaceAttachmentResource) Updatable() []string { return nil }

func (*interfaceAttachmentResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Puts a `datadack_network_interface` on a VM of the same VPC. The VM keeps running.",
		Attributes: map[string]schema.Attribute{
			"id":                   fw.Computed("The network interface's id."),
			"network_interface_id": fw.Fixed("The network interface."),
			"vm_id":                fw.Fixed("The VM."),
		},
	}
}

func (r *interfaceAttachmentResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var m interfaceAttachmentModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if _, err := r.Client.NetworkInterfaces.Attach(ctx, m.InterfaceID.ValueString(), m.VMID.ValueString()); err != nil {
		fw.AddError(&resp.Diagnostics, "attach the network interface", err)
		return
	}
	m.ID = m.InterfaceID
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *interfaceAttachmentResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var m interfaceAttachmentModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	v, err := r.Client.NetworkInterfaces.Get(ctx, m.ID.ValueString())
	if err != nil && !datadack.IsNotFound(err) {
		fw.AddError(&resp.Diagnostics, "read the network interface", err)
		return
	}
	// After an import the VM is not known yet.
	if err != nil || v.VMID == "" || !m.VMID.IsNull() && v.VMID != m.VMID.ValueString() {
		resp.State.RemoveResource(ctx)
		return
	}
	m.InterfaceID, m.VMID = types.StringValue(v.ID), types.StringValue(v.VMID)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *interfaceAttachmentResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var m interfaceAttachmentModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id := m.InterfaceID.ValueString()
	v, err := r.Client.NetworkInterfaces.Get(ctx, id)
	if datadack.IsNotFound(err) || err == nil && v.VMID != m.VMID.ValueString() {
		return // it is not attached to this VM any more
	}
	if err == nil {
		_, err = r.Client.NetworkInterfaces.Detach(ctx, id)
	}
	if err != nil {
		fw.AddError(&resp.Diagnostics, "detach the network interface", err)
	}
}

func (*interfaceAttachmentResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

// Update is never called: every field replaces the attachment.
func (*interfaceAttachmentResource) Update(context.Context, resource.UpdateRequest, *resource.UpdateResponse) {
}
