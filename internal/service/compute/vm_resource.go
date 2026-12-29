package compute

import (
	"context"
	"fmt"

	datadack "github.com/DataDack/datadack-go"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/resourcevalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/setplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	fw "github.com/DataDack/terraform-provider-datadack/internal/framework"
)

type vmResource struct{ fw.WithClient }

// NewVM is the datadack_vm resource.
func NewVM() resource.Resource { return &vmResource{} }

var (
	_ fw.Resource                           = (*vmResource)(nil)
	_ resource.ResourceWithModifyPlan       = (*vmResource)(nil)
	_ resource.ResourceWithConfigValidators = (*vmResource)(nil)
)

// vmFields are the fields that the resource and the data source share.
type vmFields struct {
	ID                    types.String `tfsdk:"id"`
	Name                  types.String `tfsdk:"name"`
	Description           types.String `tfsdk:"description"`
	MachineType           types.String `tfsdk:"machine_type"`
	ImageID               types.String `tfsdk:"image_id"`
	SubnetID              types.String `tfsdk:"subnet_id"`
	AvailabilityZone      types.String `tfsdk:"availability_zone"`
	SecurityGroupIDs      types.Set    `tfsdk:"security_group_ids"`
	SSHKeyID              types.String `tfsdk:"ssh_key_id"`
	UserData              types.String `tfsdk:"user_data"`
	PrivateIP             types.String `tfsdk:"private_ip"`
	BootDiskGB            types.Int64  `tfsdk:"boot_disk_gb"`
	PublicIPType          types.String `tfsdk:"public_ip_type"`
	TerminationProtection types.Bool   `tfsdk:"termination_protection"`
	ResourceGroupID       types.String `tfsdk:"resource_group_id"`
	Region                types.String `tfsdk:"region"`
	VPCID                 types.String `tfsdk:"vpc_id"`
	PublicIP              types.String `tfsdk:"public_ip"`
	Hostname              types.String `tfsdk:"hostname"`
}

type vmModel struct {
	vmFields
	AllowStopping types.Bool     `tfsdk:"allow_stopping_vm"`
	BillingCycle  types.String   `tfsdk:"billing_cycle"`
	Timeouts      timeouts.Value `tfsdk:"timeouts"`
}

// from fills in what DataDack says about a VM.
func (m *vmFields) from(ctx context.Context, c *datadack.Client, v *datadack.VM) error {
	groups, err := c.VMs.SecurityGroups(ctx, v.ID)
	if err != nil {
		return err
	}
	machineTypes, err := c.Catalog.MachineTypes(ctx)
	if err != nil {
		return err
	}
	name := ""
	for _, t := range machineTypes {
		if t.Is(v.MachineTypeID) {
			name = t.Name
		}
	}
	switch {
	case name != "":
		m.MachineType = types.StringValue(name)
	case m.MachineType.IsNull() || m.MachineType.IsUnknown():
		m.MachineType = types.StringValue(v.MachineTypeID) // a type that is no longer offered
	}
	set, diags := types.SetValueFrom(ctx, types.StringType, groups)
	if diags.HasError() {
		return fmt.Errorf("%v", diags)
	}
	m.SecurityGroupIDs = set
	m.ID = types.StringValue(v.ID)
	m.Name = types.StringValue(v.Name)
	m.Description = types.StringValue(v.Description)
	m.ImageID = types.StringValue(v.ImageID)
	m.SubnetID = fw.OptionalString(v.SubnetID)
	m.AvailabilityZone = types.StringValue(v.Zone)
	m.SSHKeyID = fw.OptionalString(v.SSHKeyID)
	m.UserData = fw.OptionalString(v.UserData)
	m.PrivateIP = types.StringValue(v.PrivateIP)
	m.BootDiskGB = types.Int64Value(int64(v.BootDiskGB))
	m.TerminationProtection = types.BoolValue(v.TerminationProtection)
	m.ResourceGroupID = fw.OptionalString(v.ResourceGroupID)
	m.Region = types.StringValue(v.Region)
	m.VPCID = fw.OptionalString(v.VPCID)
	m.PublicIP = types.StringValue(v.PublicIP)
	m.Hostname = types.StringValue(v.Hostname)
	switch kind := v.PublicIPSort(); {
	case kind != datadack.PublicIPReserved:
		m.PublicIPType = types.StringValue(kind)
	case m.PublicIPType.IsNull() || m.PublicIPType.IsUnknown():
		m.PublicIPType = types.StringValue(datadack.PublicIPNone)
	default: // a datadack_static_ip_attachment took over; keep what the files say
	}
	return nil
}

func (*vmResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_vm"
}

func (*vmResource) Updatable() []string {
	return []string{"name", "description", "machine_type", "security_group_ids", "boot_disk_gb", "public_ip_type",
		"termination_protection", "allow_stopping_vm", "billing_cycle", "timeouts"}
}

func (*vmResource) Schema(ctx context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	replaced := func(description string, rules ...validator.String) schema.StringAttribute {
		return schema.StringAttribute{
			MarkdownDescription: description + " Changing it replaces the resource.",
			Optional:            true,
			PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			Validators:          rules,
		}
	}
	resp.Schema = schema.Schema{
		MarkdownDescription: "A Linux virtual machine.\n\n" +
			"~> **VMs are billed monthly unless you set `billing_cycle`.** The rest of the month is charged from the wallet when the VM first runs, and a full month on the 1st of every month. " +
			"A monthly VM stays until its billing month ends, so `terraform destroy` is refused before that, and so is a change that replaces the VM. " +
			"DataDack support can delete it earlier. An `hourly` VM can be destroyed at any time.\n\n" +
			"Changing `machine_type` or `boot_disk_gb` needs the VM stopped, and so does adding or removing its public address. " +
			"Terraform stops and starts it only with `allow_stopping_vm = true`.\n\n" +
			"`terraform destroy` deletes the boot disk with the VM. It stops when the VM has snapshots, or disks that would be deleted with it, and lists them.\n\n" +
			"**Replacing a VM that has a data disk:** DataDack keeps a disk's data on the host of the VM it was last attached to, and does not delete that VM while the disk exists. " +
			"Set `lifecycle { create_before_destroy = true }` on the VM, so that the disk moves to the new VM first.\n\n" +
			"Windows is not supported yet.",
		Attributes: map[string]schema.Attribute{
			"id":          fw.ID(),
			"name":        fw.RequiredName("VM"),
			"description": fw.Description("VM"),
			"machine_type": schema.StringAttribute{
				MarkdownDescription: "The machine type's name, such as `dd.compute.16`. The `datadack_machine_types` data source lists them.",
				Required:            true,
			},
			"image_id": fw.Fixed("The operating system image, from the `datadack_image` data source."),
			"subnet_id": replaced("The subnet the VM is in. Without one the VM is in no VPC, has no private address, " +
				"and can be reached only on a public one."),
			"availability_zone": fw.OptionalFixed("The zone's code, such as `ap-south-3a`. The subnet's when left out."),
			"security_group_ids": schema.SetAttribute{
				MarkdownDescription: "The security groups of the VM. In a VPC they must be that VPC's, and its default group is used when this is left out. " +
					"**A VM outside a VPC with no group accepts all traffic.**",
				ElementType: types.StringType,
				Optional:    true, Computed: true,
				PlanModifiers: []planmodifier.Set{setplanmodifier.UseStateForUnknown()},
				Validators:    []validator.Set{setvalidator.SizeAtLeast(1)},
			},
			"ssh_key_id": replaced("The SSH key to sign in with."),
			"user_data": replaced("A script or cloud-config that runs at the first start. It begins with `#!` or `#cloud-config`. "+
				"Anyone who can read the VM or the Terraform state can read it, so keep secrets out.",
				stringvalidator.LengthAtLeast(1)),
			"private_ip": fw.OptionalFixed("The VM's address in the subnet. DataDack picks one when left out.", stringvalidator.AlsoRequires(path.MatchRoot("subnet_id"))),
			"boot_disk_gb": schema.Int64Attribute{
				MarkdownDescription: "The boot disk's size in GB, at least 10. 30 by default, which every VM's price includes. It can only grow.",
				Optional:            true, Computed: true,
				Default:    int64default.StaticInt64(30),
				Validators: []validator.Int64{int64validator.AtLeast(10)},
			},
			"public_ip_type": schema.StringAttribute{
				MarkdownDescription: "The VM's own public address: `none` (the default), `dynamic` (free, and another one after each stop) or " +
					"`static` (kept as long as the VM exists, and billed). For an address that outlives the VM use `datadack_static_ip` and leave this at `none`.",
				Optional: true, Computed: true,
				Default:    stringdefault.StaticString(datadack.PublicIPNone),
				Validators: []validator.String{stringvalidator.OneOf(datadack.PublicIPNone, datadack.PublicIPDynamic, datadack.PublicIPStatic)},
			},
			"termination_protection": schema.BoolAttribute{
				MarkdownDescription: "Makes DataDack refuse to delete the VM, for Terraform too. Off by default.",
				Optional:            true, Computed: true,
				Default: booldefault.StaticBool(false),
			},
			"resource_group_id": fw.OptionalFixed("The resource group the VM belongs to."),
			"allow_stopping_vm": fw.AllowStopping("its machine type, boot disk or public address"),
			"billing_cycle": fw.BillingCycle("Changing it also moves the disks and static IPs attached to the VM. " +
				"Going to `monthly` charges a month at once, and going to `hourly` gives back what is left of the month."),
			"region":    fw.Computed("The region's code."),
			"vpc_id":    fw.Computed("The VPC the subnet is in."),
			"public_ip": schema.StringAttribute{MarkdownDescription: "The VM's public address. Empty when it has none.", Computed: true},
			"hostname":  fw.Computed("The name the VM calls itself. DataDack picks it."),
			"timeouts":  fw.TimeoutsWithUpdate(ctx),
		},
	}
}

func (*vmResource) ConfigValidators(context.Context) []resource.ConfigValidator {
	return []resource.ConfigValidator{resourcevalidator.AtLeastOneOf(path.MatchRoot("subnet_id"), path.MatchRoot("availability_zone"))}
}

// needsStop names the first planned change that DataDack makes only on a
// stopped VM.
func needsStop(plan, state *vmModel) (field, change string) {
	switch {
	case fw.Changed(plan.MachineType, state.MachineType):
		return "machine_type", "change the machine type"
	case fw.Changed(plan.BootDiskGB, state.BootDiskGB):
		return "boot_disk_gb", "resize the boot disk"
	case fw.Changed(plan.PublicIPType, state.PublicIPType) && datadack.NeedsStop(state.PublicIPType.ValueString(), plan.PublicIPType.ValueString()):
		return "public_ip_type", "add or remove a public address"
	}
	return "", ""
}

func (r *vmResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() || r.Client == nil {
		return
	}
	var plan, state vmModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	update := !req.State.Raw.IsNull() && !fw.Replaces(ctx, r, req)
	if update {
		resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	}
	if !plan.MachineType.IsUnknown() && plan.MachineType.ValueString() != state.MachineType.ValueString() {
		if _, err := r.Client.Catalog.MachineTypeByName(ctx, plan.MachineType.ValueString()); err != nil {
			resp.Diagnostics.AddAttributeError(path.Root("machine_type"), "Unknown machine type", err.Error())
		}
	}
	if plan.BillingCycle.ValueString() != datadack.BillingHourly && (!update || fw.SetsBilling(plan.BillingCycle, state.BillingCycle)) {
		resp.Diagnostics.AddAttributeWarning(path.Root("billing_cycle"), "A monthly VM stays until its billing month ends",
			"Terraform cannot destroy or replace it before that; DataDack support can delete it earlier. "+
				"With billing_cycle = \"hourly\" it can be destroyed at any time.")
	}
	if !update || resp.Diagnostics.HasError() {
		return
	}
	if plan.BootDiskGB.ValueInt64() < state.BootDiskGB.ValueInt64() && !plan.BootDiskGB.IsUnknown() {
		resp.Diagnostics.AddAttributeError(path.Root("boot_disk_gb"), "A disk can only grow",
			fmt.Sprintf("The boot disk has %d GB. Set at least that.", state.BootDiskGB.ValueInt64()))
		return
	}
	if field, change := needsStop(&plan, &state); field != "" {
		fw.CheckMayStop(ctx, r.Client, &resp.Diagnostics, plan.AllowStopping, state.ID.ValueString(), field, change)
	}
}

// place finds the region and zone of a new VM: its subnet's, or the zone it
// names.
func (r *vmResource) place(ctx context.Context, m *vmModel) (region, zone string, err error) {
	var z *datadack.Zone
	if code := m.AvailabilityZone.ValueString(); code != "" {
		z, err = r.Client.Zones.ByCode(ctx, code)
	} else {
		var sub *datadack.Subnet
		if sub, err = r.Client.Subnets.Get(ctx, m.SubnetID.ValueString()); err == nil {
			z, err = r.Client.Zones.ByID(ctx, sub.AvailabilityZoneID)
		}
	}
	if err != nil {
		return "", "", err
	}
	return z.RegionCode, z.Code, nil
}

func groupIDs(set types.Set) []string {
	var out []string
	for _, e := range set.Elements() {
		if s, ok := e.(types.String); ok {
			out = append(out, s.ValueString())
		}
	}
	return out
}

func (r *vmResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var m vmModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := fw.Limit(ctx, &resp.Diagnostics, fw.CreateTimeout, m.Timeouts.Create)
	defer cancel()
	fail := func(err error) { fw.AddError(&resp.Diagnostics, "create the VM", err) }
	region, zone, err := r.place(ctx, &m)
	if err != nil {
		fail(err)
		return
	}
	machineType, err := r.Client.Catalog.MachineTypeByName(ctx, m.MachineType.ValueString())
	if err != nil {
		fail(err)
		return
	}
	v, err := r.Client.VMs.Create(ctx, datadack.VMCreate{
		Name: m.Name.ValueString(), Description: m.Description.ValueString(), Region: region, Zone: zone, MachineTypeID: machineType.ID,
		ImageID: m.ImageID.ValueString(), SubnetID: m.SubnetID.ValueString(), SecurityGroupIDs: groupIDs(m.SecurityGroupIDs),
		SSHKeyID: m.SSHKeyID.ValueString(), ResourceGroupID: m.ResourceGroupID.ValueString(), UserData: m.UserData.ValueString(),
		PrivateIP: m.PrivateIP.ValueString(), BootDiskGB: int(m.BootDiskGB.ValueInt64()), PublicIP: m.PublicIPType.ValueString(),
		TerminationProtection: m.TerminationProtection.ValueBool(), BillingCycle: fw.NewBilling(m.BillingCycle),
	})
	if err != nil {
		fail(err)
		return
	}
	m.BillingCycle = types.StringValue(fw.NewBilling(m.BillingCycle))
	// From here on the VM exists, so it goes into the state whatever happens
	// next. The id alone is enough to find or delete it.
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), v.ID)...)
	save := func(v *datadack.VM) {
		if err := m.from(ctx, r.Client, v); err != nil {
			fail(err)
			return
		}
		resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
	}
	save(v)
	if v, err = r.Client.VMs.WaitRunning(ctx, v.ID); err != nil {
		fail(err)
		return
	}
	save(v)
}

func (r *vmResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var m vmModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	v, err := r.Client.VMs.Get(ctx, m.ID.ValueString())
	if datadack.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err == nil {
		err = m.from(ctx, r.Client, v)
	}
	if err != nil {
		fw.AddError(&resp.Diagnostics, "read the VM", err)
		return
	}
	fw.ReadBilling(ctx, r.Client, v.ID, &m.BillingCycle)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *vmResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var m, old vmModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &old)...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := fw.Limit(ctx, &resp.Diagnostics, fw.UpdateTimeout, m.Timeouts.Update)
	defer cancel()
	if err := r.update(ctx, &m, &old); err != nil {
		fw.AddError(&resp.Diagnostics, "update the VM", err)
		return
	}
	v, err := r.Client.VMs.Get(ctx, old.ID.ValueString())
	if err == nil {
		err = m.from(ctx, r.Client, v)
	}
	if err != nil {
		fw.AddError(&resp.Diagnostics, "read the VM", err)
		return
	}
	if m.BillingCycle.IsUnknown() {
		fw.ReadBilling(ctx, r.Client, v.ID, &m.BillingCycle)
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *vmResource) update(ctx context.Context, m, old *vmModel) error {
	id, vms := old.ID.ValueString(), r.Client.VMs
	if fw.Changed(m.Name, old.Name) || fw.Changed(m.Description, old.Description) || fw.Changed(m.TerminationProtection, old.TerminationProtection) {
		if _, err := vms.Update(ctx, id, datadack.VMUpdate{
			Name: m.Name.ValueString(), Description: m.Description.ValueString(), TerminationProtection: m.TerminationProtection.ValueBoolPointer(),
		}); err != nil {
			return err
		}
	}
	if fw.Changed(m.SecurityGroupIDs, old.SecurityGroupIDs) {
		if err := vms.SetSecurityGroups(ctx, id, groupIDs(m.SecurityGroupIDs)); err != nil {
			return err
		}
	}
	if fw.SetsBilling(m.BillingCycle, old.BillingCycle) {
		if err := vms.SetBillingCycle(ctx, id, m.BillingCycle.ValueString()); err != nil {
			return err
		}
	}
	setAddress := func() error {
		if !fw.Changed(m.PublicIPType, old.PublicIPType) {
			return nil
		}
		_, err := vms.SetPublicIP(ctx, id, m.PublicIPType.ValueString())
		return err
	}
	if field, _ := needsStop(m, old); field == "" {
		return setAddress()
	}
	return fw.WhileStopped(ctx, r.Client, id, func() error {
		if fw.Changed(m.MachineType, old.MachineType) {
			t, err := r.Client.Catalog.MachineTypeByName(ctx, m.MachineType.ValueString())
			if err != nil {
				return err
			}
			if _, err := vms.SetMachineType(ctx, id, t.ID); err != nil {
				return err
			}
		}
		if fw.Changed(m.BootDiskGB, old.BootDiskGB) {
			if err := vms.ResizeBootDisk(ctx, id, int(m.BootDiskGB.ValueInt64())); err != nil {
				return err
			}
		}
		return setAddress()
	})
}

func (r *vmResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var m vmModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := fw.Limit(ctx, &resp.Diagnostics, fw.DeleteTimeout, m.Timeouts.Delete)
	defer cancel()
	id := m.ID.ValueString()
	if !fw.Empty(ctx, &resp.Diagnostics, "VM", id, r.Client.VMs.Contents) {
		return
	}
	err := r.Client.VMs.DeleteAfterDisks(ctx, id)
	if datadack.IsHoldingDisks(err) {
		resp.Diagnostics.AddError("The VM still holds the data of a disk",
			err.Error()+"\n\nDataDack keeps a disk's data on the host of the VM it was last attached to, also after detaching it. "+
				"Delete the disk, or attach it to another VM in the same zone. When Terraform replaces this VM, "+
				"set lifecycle { create_before_destroy = true } on it, so that the disk moves to the new VM first.")
		return
	}
	if datadack.IsInBillingMonth(err) {
		resp.Diagnostics.AddError("The VM stays until its billing month ends",
			err.Error()+"\n\nTo have it deleted on that day, open the VM in the DataDack console and choose Terminate. "+
				"Terraform then notices by itself that it is gone. For an earlier deletion, contact DataDack support.")
		return
	}
	if err == nil {
		err = r.Client.VMs.WaitGone(ctx, id)
	}
	if err != nil {
		fw.AddError(&resp.Diagnostics, "delete the VM", err)
	}
}

func (*vmResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
