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

type ipAttachmentResource struct{ fw.WithClient }

// NewStaticIPAttachment is the datadack_static_ip_attachment resource.
func NewStaticIPAttachment() resource.Resource { return &ipAttachmentResource{} }

var (
	_ fw.Resource                     = (*ipAttachmentResource)(nil)
	_ resource.ResourceWithModifyPlan = (*ipAttachmentResource)(nil)
)

type ipAttachmentModel struct {
	ID         types.String `tfsdk:"id"`
	StaticIPID types.String `tfsdk:"static_ip_id"`
	VMID       types.String `tfsdk:"vm_id"`
	IPAddress  types.String `tfsdk:"ip_address"`
}

func (m *ipAttachmentModel) from(v *datadack.StaticIP) {
	m.ID, m.StaticIPID = types.StringValue(v.ID), types.StringValue(v.ID)
	m.VMID, m.IPAddress = types.StringValue(v.VMID()), types.StringValue(v.IPAddress)
}

func (*ipAttachmentResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_static_ip_attachment"
}

func (*ipAttachmentResource) Updatable() []string { return nil }

func (*ipAttachmentResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Gives a static IP to a VM.\n\n" +
			"~> **This restarts the VM.** A VM takes its public address when it starts, so Terraform stops a running VM, " +
			"attaches or detaches the address, and starts it again. The plan warns about it.\n\n" +
			"The address replaces the VM's own public one, so leave `public_ip_type` at `none` on the VM.",
		Attributes: map[string]schema.Attribute{
			"id":           fw.Computed("The static IP's id."),
			"static_ip_id": fw.Fixed("The static IP."),
			"vm_id":        fw.Fixed("The VM."),
			"ip_address":   fw.Computed("The address."),
		},
	}
}

// ModifyPlan warns before a VM that runs now is restarted.
func (r *ipAttachmentResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if r.Client == nil || !req.State.Raw.IsNull() && !req.Plan.Raw.IsNull() && !fw.Replaces(ctx, r, req) {
		return
	}
	ids := map[string]bool{}
	var m ipAttachmentModel
	if !req.State.Raw.IsNull() {
		resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
		ids[m.VMID.ValueString()] = true
	}
	if !req.Plan.Raw.IsNull() {
		resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
		ids[m.VMID.ValueString()] = true // "" while the VM does not exist yet
	}
	delete(ids, "")
	for id := range ids {
		if v, err := r.Client.VMs.Get(ctx, id); err == nil && v.Status == datadack.StatusRunning {
			resp.Diagnostics.AddWarning("The VM "+v.Name+" will restart", "Attaching or detaching a static IP needs the VM stopped. Terraform stops it and starts it again.")
		}
	}
}

func (r *ipAttachmentResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var m ipAttachmentModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, fw.CreateTimeout)
	defer cancel()
	id, vm := m.StaticIPID.ValueString(), m.VMID.ValueString()
	v, err := r.Client.StaticIPs.Get(ctx, id)
	if err == nil && v.AttachedID != "" && v.AttachedID != vm {
		resp.Diagnostics.AddError("The static IP is in use", v.IPAddress+" is attached to a "+v.AttachedType+" ("+v.AttachedID+"). Detach it there first.")
		return
	}
	if err == nil && v.AttachedID != vm {
		err = fw.WhileStopped(ctx, r.Client, vm, func() error {
			attached, err := r.Client.StaticIPs.Attach(ctx, id, vm)
			if err == nil {
				// Saved now, so that it is known even if the VM does not start.
				v = attached
				m.from(v)
				resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
			}
			return err
		})
	}
	if err != nil {
		fw.AddError(&resp.Diagnostics, "attach the static IP", err)
		return
	}
	m.from(v)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *ipAttachmentResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var m ipAttachmentModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	v, err := r.Client.StaticIPs.Get(ctx, m.ID.ValueString())
	if err != nil && !datadack.IsNotFound(err) {
		fw.AddError(&resp.Diagnostics, "read the static IP", err)
		return
	}
	// After an import the VM is not known yet.
	if err != nil || v.VMID() == "" || !m.VMID.IsNull() && v.VMID() != m.VMID.ValueString() {
		resp.State.RemoveResource(ctx)
		return
	}
	m.from(v)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

// Update is never called: every field replaces the attachment.
func (*ipAttachmentResource) Update(context.Context, resource.UpdateRequest, *resource.UpdateResponse) {
}

func (r *ipAttachmentResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var m ipAttachmentModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, fw.DeleteTimeout)
	defer cancel()
	id, vm := m.StaticIPID.ValueString(), m.VMID.ValueString()
	v, err := r.Client.StaticIPs.Get(ctx, id)
	if datadack.IsNotFound(err) || err == nil && v.VMID() != vm {
		return // it is not attached to this VM any more
	}
	if err == nil {
		err = fw.WhileStopped(ctx, r.Client, vm, func() error {
			_, err := r.Client.StaticIPs.Detach(ctx, id)
			return err
		})
	}
	if err != nil {
		fw.AddError(&resp.Diagnostics, "detach the static IP", err)
	}
}

func (*ipAttachmentResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
