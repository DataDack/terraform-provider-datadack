package storage

import (
	"context"

	datadack "github.com/DataDack/datadack-go"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	fw "github.com/DataDack/terraform-provider-datadack/internal/framework"
)

type snapshotResource struct{ fw.WithClient }

// NewVMSnapshot is the datadack_vm_snapshot resource.
func NewVMSnapshot() resource.Resource { return &snapshotResource{} }

var _ fw.Resource = (*snapshotResource)(nil)

type snapshotModel struct {
	ID          types.String   `tfsdk:"id"`
	Name        types.String   `tfsdk:"name"`
	Description types.String   `tfsdk:"description"`
	VMID        types.String   `tfsdk:"vm_id"`
	SizeGB      types.Int64    `tfsdk:"size_gb"`
	Timeouts    timeouts.Value `tfsdk:"timeouts"`
}

func (m *snapshotModel) from(v *datadack.Snapshot) {
	m.ID, m.Name, m.VMID = types.StringValue(v.ID), types.StringValue(v.Name), types.StringValue(v.VMID)
	m.Description, m.SizeGB = fw.OptionalString(v.Description), types.Int64Value(int64(v.SizeGB))
}

func (*snapshotResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_vm_snapshot"
}

func (*snapshotResource) Updatable() []string { return []string{"name", "description", "timeouts"} }

// about is a description that can be emptied.
func about(what string) schema.StringAttribute {
	return schema.StringAttribute{MarkdownDescription: "What the " + what + " is for.", Optional: true, Validators: []validator.String{stringvalidator.LengthBetween(1, 500)}}
}

func (*snapshotResource) Schema(ctx context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "A copy of all disks of a VM as they are when Terraform creates it. The VM can keep running. " +
			"To go back to it, use the console or `ddc compute revert-vm-to-snapshot`.\n\n" +
			"A snapshot is billed for every hour it exists, by the size of the disks. A VM can have 10. " +
			"While it has any, its disks cannot be attached, detached or resized: add `depends_on` for the VM's `datadack_disk_attachment` resources.\n\n" +
			"~> A snapshot is kept on the VM's host and is deleted with the VM, so it does not replace a backup.",
		Attributes: map[string]schema.Attribute{
			"id":          fw.ID(),
			"name":        fw.RequiredName("snapshot"),
			"description": about("snapshot"),
			"vm_id":       fw.Fixed("The VM, which must be running or stopped."),
			"size_gb": schema.Int64Attribute{MarkdownDescription: "The size of the disks together, which is what is billed.", Computed: true,
				PlanModifiers: []planmodifier.Int64{int64planmodifier.UseStateForUnknown()}},
			"timeouts": fw.Timeouts(ctx),
		},
	}
}

func (r *snapshotResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var m snapshotModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := fw.Limit(ctx, &resp.Diagnostics, fw.CreateTimeout, m.Timeouts.Create)
	defer cancel()
	defer fw.LockVM(m.VMID.ValueString())()
	v, err := r.Client.Snapshots.Create(ctx, datadack.SnapshotCreate{VMID: m.VMID.ValueString(), Name: m.Name.ValueString(), Description: m.Description.ValueString()})
	if err != nil {
		fw.AddError(&resp.Diagnostics, "take the snapshot", err)
		return
	}
	m.from(v)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
	if _, err = r.Client.Snapshots.WaitAvailable(ctx, v.ID); err != nil {
		fw.AddError(&resp.Diagnostics, "take the snapshot", err)
	}
}

func (r *snapshotResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var m snapshotModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	v, err := r.Client.Snapshots.Get(ctx, m.ID.ValueString())
	if datadack.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		fw.AddError(&resp.Diagnostics, "read the snapshot", err)
		return
	}
	m.from(v)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *snapshotResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var m snapshotModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	text := m.Description.ValueString()
	v, err := r.Client.Snapshots.Update(ctx, m.ID.ValueString(), datadack.SnapshotUpdate{Name: m.Name.ValueString(), Description: &text})
	if err != nil {
		fw.AddError(&resp.Diagnostics, "update the snapshot", err)
		return
	}
	m.from(v)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *snapshotResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var m snapshotModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := fw.Limit(ctx, &resp.Diagnostics, fw.DeleteTimeout, m.Timeouts.Delete)
	defer cancel()
	defer fw.LockVM(m.VMID.ValueString())()
	if err := deleteSnapshot(ctx, r.Client, m.ID.ValueString()); err != nil {
		fw.AddError(&resp.Diagnostics, "delete the snapshot", err)
	}
}

func deleteSnapshot(ctx context.Context, c *datadack.Client, id string) error {
	if err := c.Snapshots.Delete(ctx, id); err != nil {
		return err
	}
	return c.Snapshots.WaitGone(ctx, id)
}

func (*snapshotResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
