// Package storage holds data disks.
package storage

import (
	"context"
	"fmt"

	datadack "github.com/DataDack/datadack-go"
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	fw "github.com/DataDack/terraform-provider-datadack/internal/framework"
)

type diskResource struct{ fw.WithClient }

// NewDisk is the datadack_disk resource.
func NewDisk() resource.Resource { return &diskResource{} }

var (
	_ fw.Resource                     = (*diskResource)(nil)
	_ resource.ResourceWithModifyPlan = (*diskResource)(nil)
)

// diskFields are the fields that the resource and the data source share.
type diskFields struct {
	ID               types.String `tfsdk:"id"`
	Name             types.String `tfsdk:"name"`
	Description      types.String `tfsdk:"description"`
	SizeGB           types.Int64  `tfsdk:"size_gb"`
	AvailabilityZone types.String `tfsdk:"availability_zone"`
	Region           types.String `tfsdk:"region"`
}

type diskModel struct {
	diskFields
	AllowStopping types.Bool   `tfsdk:"allow_stopping_vm"`
	BillingCycle  types.String `tfsdk:"billing_cycle"`
}

func (m *diskFields) from(v *datadack.Disk) {
	m.ID = types.StringValue(v.ID)
	m.Name = types.StringValue(v.Name)
	m.Description = types.StringValue(v.Description)
	m.SizeGB = types.Int64Value(int64(v.SizeGB))
	m.AvailabilityZone = types.StringValue(v.Zone)
	m.Region = types.StringValue(v.Region)
}

func (*diskResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_disk"
}

func (*diskResource) Updatable() []string {
	return []string{"name", "description", "size_gb", "allow_stopping_vm", "billing_cycle"}
}

func (*diskResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "A data disk. Attach it to a VM with `datadack_disk_attachment`.\n\n" +
			"~> **Disks are billed monthly unless you set `billing_cycle`.** The full month is charged from the wallet when the disk is created.\n\n" +
			"A disk that was attached before can grow only while it is attached to a stopped VM.",
		Attributes: map[string]schema.Attribute{
			"id":          fw.ID(),
			"name":        fw.RequiredName("disk"),
			"description": fw.Description("disk"),
			"size_gb": schema.Int64Attribute{
				MarkdownDescription: "The size in GB. It can only grow. Afterwards, grow the file system inside the VM yourself.",
				Required:            true,
				Validators:          []validator.Int64{int64validator.Between(1, 65536)},
			},
			"availability_zone": fw.Fixed("The zone's code, such as `ap-south-3a`. It must be the VM's."),
			"region":            fw.Computed("The region's code."),
			"allow_stopping_vm": fw.AllowStopping("the size of a disk that is attached to it"),
			"billing_cycle":     fw.BillingCycle("It cannot be changed later. A disk that is attached to a VM is billed like the VM."),
		},
	}
}

func (r *diskResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() || req.State.Raw.IsNull() || r.Client == nil || fw.Replaces(ctx, r, req) {
		return
	}
	var plan, state diskModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	fw.KeepBilling(&resp.Diagnostics, plan.BillingCycle, state.BillingCycle, "disk")
	if resp.Diagnostics.HasError() || !fw.Changed(plan.SizeGB, state.SizeGB) {
		return
	}
	if plan.SizeGB.ValueInt64() < state.SizeGB.ValueInt64() {
		resp.Diagnostics.AddAttributeError(path.Root("size_gb"), "A disk can only grow",
			fmt.Sprintf("The disk has %d GB. Set at least that, or make a new disk and copy the data.", state.SizeGB.ValueInt64()))
		return
	}
	d, err := r.Client.Disks.Get(ctx, state.ID.ValueString())
	if err != nil {
		fw.AddError(&resp.Diagnostics, "read the disk", err)
		return
	}
	if d.VMID != "" {
		fw.CheckMayStop(ctx, r.Client, &resp.Diagnostics, plan.AllowStopping, d.VMID, "size_gb", "resize this disk")
	}
}

func (r *diskResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var m diskModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	zone, err := r.Client.Zones.ByCode(ctx, m.AvailabilityZone.ValueString())
	if err != nil {
		resp.Diagnostics.AddAttributeError(path.Root("availability_zone"), "Unknown availability zone", err.Error())
		return
	}
	v, err := r.Client.Disks.Create(ctx, datadack.DiskCreate{
		Name: m.Name.ValueString(), Description: m.Description.ValueString(), SizeGB: int(m.SizeGB.ValueInt64()),
		Region: zone.RegionCode, Zone: zone.Code, BillingCycle: fw.NewBilling(m.BillingCycle),
	})
	if err != nil {
		fw.AddError(&resp.Diagnostics, "create the disk", err)
		return
	}
	m.from(v)
	m.BillingCycle = types.StringValue(fw.NewBilling(m.BillingCycle))
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *diskResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var m diskModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	v, err := r.Client.Disks.Get(ctx, m.ID.ValueString())
	if datadack.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		fw.AddError(&resp.Diagnostics, "read the disk", err)
		return
	}
	m.from(v)
	fw.ReadBilling(ctx, r.Client, v.ID, &m.BillingCycle)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *diskResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var m, old diskModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &old)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id := old.ID.ValueString()
	v, err := r.Client.Disks.Update(ctx, id, datadack.DiskUpdate{Name: m.Name.ValueString(), Description: m.Description.ValueString()})
	if err == nil && fw.Changed(m.SizeGB, old.SizeGB) {
		v, err = r.resize(ctx, id, int(m.SizeGB.ValueInt64()))
	}
	if err != nil {
		fw.AddError(&resp.Diagnostics, "update the disk", err)
		return
	}
	m.from(v)
	if m.BillingCycle.IsUnknown() {
		fw.ReadBilling(ctx, r.Client, v.ID, &m.BillingCycle)
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *diskResource) resize(ctx context.Context, id string, sizeGB int) (*datadack.Disk, error) {
	v, err := r.Client.Disks.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if v.VMID == "" {
		return r.Client.Disks.Resize(ctx, id, sizeGB)
	}
	ctx, cancel := context.WithTimeout(ctx, fw.UpdateTimeout)
	defer cancel()
	err = fw.WhileStopped(ctx, r.Client, v.VMID, func() (err error) {
		v, err = r.Client.Disks.Resize(ctx, id, sizeGB)
		return err
	})
	return v, err
}

func (r *diskResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var m diskModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.Client.Disks.Delete(ctx, m.ID.ValueString()); err != nil {
		fw.AddError(&resp.Diagnostics, "delete the disk", err)
	}
}

func (*diskResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
