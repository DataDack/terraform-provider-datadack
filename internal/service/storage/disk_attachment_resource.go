package storage

import (
	"context"

	datadack "github.com/DataDack/datadack-go"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	fw "github.com/DataDack/terraform-provider-datadack/internal/framework"
)

type attachmentResource struct{ fw.WithClient }

// NewDiskAttachment is the datadack_disk_attachment resource.
func NewDiskAttachment() resource.Resource { return &attachmentResource{} }

var _ fw.Resource = (*attachmentResource)(nil)

type attachmentModel struct {
	ID     types.String `tfsdk:"id"`
	DiskID types.String `tfsdk:"disk_id"`
	VMID   types.String `tfsdk:"vm_id"`
}

func (m *attachmentModel) from(v *datadack.Disk) {
	m.ID, m.DiskID, m.VMID = types.StringValue(v.ID), types.StringValue(v.ID), types.StringValue(v.VMID)
}

func (*attachmentResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_disk_attachment"
}

func (*attachmentResource) Updatable() []string { return nil }

func (*attachmentResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Attaches a data disk to a VM. The VM can keep running.\n\n" +
			"DataDack cannot attach or detach disks while the VM has snapshots. " +
			"Before you detach a disk in use, unmount it inside the VM.",
		Attributes: map[string]schema.Attribute{
			"id":      fw.Computed("The disk's id."),
			"disk_id": fw.Fixed("The disk."),
			"vm_id":   fw.Fixed("The VM. It must be in the disk's zone."),
		},
	}
}

func (r *attachmentResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var m attachmentModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	defer fw.LockVM(m.VMID.ValueString())()
	v, err := r.Client.Disks.Attach(ctx, m.DiskID.ValueString(), m.VMID.ValueString())
	if err != nil {
		fw.AddError(&resp.Diagnostics, "attach the disk", err)
		return
	}
	m.from(v)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *attachmentResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var m attachmentModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	v, err := r.Client.Disks.Get(ctx, m.ID.ValueString())
	if err != nil && !datadack.IsNotFound(err) {
		fw.AddError(&resp.Diagnostics, "read the disk", err)
		return
	}
	// After an import the VM is not known yet.
	if err != nil || v.VMID == "" || !m.VMID.IsNull() && v.VMID != m.VMID.ValueString() {
		resp.State.RemoveResource(ctx)
		return
	}
	m.from(v)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

// Update is never called: every field replaces the attachment.
func (*attachmentResource) Update(context.Context, resource.UpdateRequest, *resource.UpdateResponse) {
}

func (r *attachmentResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var m attachmentModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	defer fw.LockVM(m.VMID.ValueString())()
	v, err := r.Client.Disks.Get(ctx, m.DiskID.ValueString())
	if datadack.IsNotFound(err) || err == nil && v.VMID != m.VMID.ValueString() {
		return // it is not attached to this VM any more
	}
	if err == nil {
		_, err = r.Client.Disks.Detach(ctx, m.DiskID.ValueString())
	}
	if err != nil {
		fw.AddError(&resp.Diagnostics, "detach the disk", err)
	}
}

func (*attachmentResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
