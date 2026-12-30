package storage

import (
	"context"

	datadack "github.com/DataDack/datadack-go"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/types"

	fw "github.com/DataDack/terraform-provider-datadack/internal/framework"
)

type scheduleAttachmentResource struct{ fw.WithClient }

// NewSnapshotScheduleAttachment is the datadack_snapshot_schedule_attachment
// resource.
func NewSnapshotScheduleAttachment() resource.Resource { return &scheduleAttachmentResource{} }

var _ fw.Resource = (*scheduleAttachmentResource)(nil)

type scheduleAttachmentModel struct {
	ID              types.String   `tfsdk:"id"`
	ScheduleID      types.String   `tfsdk:"snapshot_schedule_id"`
	VMID            types.String   `tfsdk:"vm_id"`
	DeleteSnapshots types.Bool     `tfsdk:"delete_snapshots"`
	Timeouts        timeouts.Value `tfsdk:"timeouts"`
}

func (*scheduleAttachmentResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_snapshot_schedule_attachment"
}

func (*scheduleAttachmentResource) Updatable() []string {
	return []string{"delete_snapshots", "timeouts"}
}

func (*scheduleAttachmentResource) Schema(ctx context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Has a `datadack_snapshot_schedule` take snapshots of a VM. A VM can have one schedule.\n\n" +
			"Terraform does not destroy a VM that has snapshots, because they would be lost with it. " +
			"Set `delete_snapshots` when the ones of this schedule may go, and apply that before you destroy the VM.",
		Attributes: map[string]schema.Attribute{
			"id":                   fw.Computed("The VM's id."),
			"snapshot_schedule_id": fw.Fixed("The schedule."),
			"vm_id":                fw.Fixed("The VM."),
			"delete_snapshots": schema.BoolAttribute{MarkdownDescription: "Whether destroying this also deletes the snapshots that the schedule took of the VM. False by default.",
				Optional: true, Computed: true, Default: booldefault.StaticBool(false)},
			"timeouts": timeouts.Attributes(ctx, timeouts.Opts{Delete: true, DeleteDescription: "How long deleting the snapshots may take. 20 minutes by default."}),
		},
	}
}

func (r *scheduleAttachmentResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var m scheduleAttachmentModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.Client.Snapshots.AttachSchedule(ctx, m.ScheduleID.ValueString(), m.VMID.ValueString()); err != nil {
		fw.AddError(&resp.Diagnostics, "give the VM its snapshot schedule", err)
		return
	}
	m.ID = m.VMID
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *scheduleAttachmentResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var m scheduleAttachmentModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	schedule, err := r.Client.Snapshots.ScheduleOf(ctx, m.ID.ValueString())
	if err != nil {
		fw.AddError(&resp.Diagnostics, "read the VM's snapshot schedule", err)
		return
	}
	// After an import only the VM is known.
	if schedule == "" || !m.ScheduleID.IsNull() && schedule != m.ScheduleID.ValueString() {
		resp.State.RemoveResource(ctx)
		return
	}
	m.VMID, m.ScheduleID = m.ID, types.StringValue(schedule)
	if m.DeleteSnapshots.IsNull() {
		m.DeleteSnapshots = types.BoolValue(false)
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

// Update only remembers what to do on destroy.
func (*scheduleAttachmentResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var m scheduleAttachmentModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *scheduleAttachmentResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var m scheduleAttachmentModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := fw.Limit(ctx, &resp.Diagnostics, fw.DeleteTimeout, m.Timeouts.Delete)
	defer cancel()
	vm, schedule := m.VMID.ValueString(), m.ScheduleID.ValueString()
	now, err := r.Client.Snapshots.ScheduleOf(ctx, vm)
	if err == nil && now == schedule {
		err = r.Client.Snapshots.DetachSchedule(ctx, vm)
	}
	if err != nil {
		fw.AddError(&resp.Diagnostics, "take the snapshot schedule off the VM", err)
		return
	}
	if !m.DeleteSnapshots.ValueBool() {
		return
	}
	defer fw.LockVM(vm)()
	rows, err := r.Client.Snapshots.List(ctx, datadack.SnapshotFilter{VMID: vm, ScheduleID: schedule})
	for _, v := range rows {
		if err == nil {
			err = deleteSnapshot(ctx, r.Client, v.ID)
		}
	}
	if err != nil {
		fw.AddError(&resp.Diagnostics, "delete the schedule's snapshots of the VM", err)
	}
}

func (*scheduleAttachmentResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
