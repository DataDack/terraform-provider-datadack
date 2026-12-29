// Package autoscaling holds launch templates and auto scaling groups.
package autoscaling

import (
	"context"
	"errors"

	datadack "github.com/DataDack/datadack-go"
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	fw "github.com/DataDack/terraform-provider-datadack/internal/framework"
)

type templateResource struct{ fw.WithClient }

// NewLaunchTemplate is the datadack_launch_template resource.
func NewLaunchTemplate() resource.Resource { return &templateResource{} }

var _ fw.Resource = (*templateResource)(nil)

type templateModel struct {
	ID               types.String    `tfsdk:"id"`
	Name             types.String    `tfsdk:"name"`
	Description      types.String    `tfsdk:"description"`
	Region           types.String    `tfsdk:"region"`
	MachineType      types.String    `tfsdk:"machine_type"`
	ImageID          types.String    `tfsdk:"image_id"`
	SSHKeyID         types.String    `tfsdk:"ssh_key_id"`
	SecurityGroupIDs types.Set       `tfsdk:"security_group_ids"`
	UserData         types.String    `tfsdk:"user_data"`
	BootDiskGB       types.Int64     `tfsdk:"boot_disk_gb"`
	DataDisks        []dataDiskModel `tfsdk:"data_disks"`
	PublicIPType     types.String    `tfsdk:"public_ip_type"`
	BillingCycle     types.String    `tfsdk:"billing_cycle"`
	Version          types.Int64     `tfsdk:"version"`
}

type dataDiskModel struct {
	SizeGB       types.Int64 `tfsdk:"size_gb"`
	DeleteWithVM types.Bool  `tfsdk:"delete_with_vm"`
}

// from fills in one version. The id stays the one that Terraform knows.
func (m *templateModel) from(ctx context.Context, c *datadack.Client, t *datadack.LaunchTemplate) error {
	if t.MachineTypeID == "" {
		m.MachineType = types.StringNull()
	} else {
		names, err := fw.MachineTypeNames(ctx, c, []string{t.MachineTypeID}, []string{m.MachineType.ValueString()})
		if err != nil {
			return err
		}
		m.MachineType = types.StringValue(names[0])
	}
	if m.ID.IsNull() || m.ID.IsUnknown() {
		m.ID = types.StringValue(t.ID)
	}
	m.Name = types.StringValue(t.Name)
	m.Description = fw.OptionalString(t.Description)
	m.Region = types.StringValue(t.Region)
	m.ImageID = fw.OptionalString(t.ImageID)
	m.SSHKeyID = fw.OptionalString(t.SSHKeyID)
	m.SecurityGroupIDs = fw.SetOf(t.SecurityGroupIDs)
	m.UserData = fw.OptionalString(t.UserData)
	m.BootDiskGB = fw.OptionalInt(t.BootDiskGB)
	m.DataDisks = nil
	for _, d := range t.DataDisks {
		m.DataDisks = append(m.DataDisks, dataDiskModel{types.Int64Value(int64(d.SizeGB)), types.BoolValue(d.DeleteWithVM == nil || *d.DeleteWithVM)})
	}
	m.PublicIPType = types.StringValue(t.PublicIP())
	m.BillingCycle = types.StringValue(t.BillingCycle)
	m.Version = types.Int64Value(int64(t.Version))
	return nil
}

func (m *templateModel) input(ctx context.Context, c *datadack.Client) (datadack.LaunchTemplateInput, error) {
	in := datadack.LaunchTemplateInput{Name: m.Name.ValueString(), Description: m.Description.ValueString(), Region: m.Region.ValueString(),
		ImageID: m.ImageID.ValueString(), SSHKeyID: m.SSHKeyID.ValueString(), SecurityGroupIDs: fw.Strings(m.SecurityGroupIDs), UserData: m.UserData.ValueString(),
		BootDiskGB: int(m.BootDiskGB.ValueInt64()), PublicIP: m.PublicIPType.ValueString(), BillingCycle: m.BillingCycle.ValueString()}
	for _, d := range m.DataDisks {
		in.DataDisks = append(in.DataDisks, datadack.LaunchDataDisk{SizeGB: int(d.SizeGB.ValueInt64()), DeleteWithVM: d.DeleteWithVM.ValueBoolPointer()})
	}
	if name := m.MachineType.ValueString(); name != "" {
		t, err := c.Catalog.MachineTypeByName(ctx, name)
		if err != nil {
			return in, err
		}
		in.MachineTypeID = t.ID
	}
	return in, nil
}

func (*templateResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_launch_template"
}

func (*templateResource) Updatable() []string {
	return []string{"description", "machine_type", "image_id", "ssh_key_id", "security_group_ids", "user_data", "boot_disk_gb", "data_disks", "public_ip_type", "billing_cycle"}
}

func (*templateResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "The recipe that an auto scaling group launches VMs from.\n\n" +
			"DataDack never changes a template's version. A change here makes a new version and makes it the default one, for VMs launched from then on. " +
			"VMs that run already stay as they are, unless the group has an `instance_refresh`.",
		Attributes: map[string]schema.Attribute{
			"id":                 fw.ID(),
			"name":               fw.Fixed("The template's name, 2 to 100 characters. Each name can be used once in an account.", fw.NameRules()...),
			"description":        schema.StringAttribute{MarkdownDescription: "What the template is for.", Optional: true, Validators: []validator.String{stringvalidator.LengthBetween(1, 500)}},
			"region":             fw.Fixed("The region's code, such as `ap-south-3`."),
			"machine_type":       schema.StringAttribute{MarkdownDescription: "The machine type's name, such as `dd.compute.8`. It may be left to the group's `machine_types`.", Optional: true, Validators: []validator.String{stringvalidator.LengthAtLeast(1)}},
			"image_id":           schema.StringAttribute{MarkdownDescription: "The operating system image. `datadack_image` finds one.", Required: true},
			"ssh_key_id":         schema.StringAttribute{MarkdownDescription: "The SSH key that can sign in to the VMs.", Optional: true, Validators: []validator.String{stringvalidator.LengthAtLeast(1)}},
			"security_group_ids": fw.OptionalSet("The security groups of the VMs, from the VPC of the group's subnets."),
			"user_data":          schema.StringAttribute{MarkdownDescription: "A script or cloud-config that runs at a VM's first start.", Optional: true, Validators: []validator.String{stringvalidator.LengthAtLeast(1)}},
			"boot_disk_gb":       schema.Int64Attribute{MarkdownDescription: "The boot disk's size in GB, at least 10. 10 by default.", Optional: true, Computed: true, Default: int64default.StaticInt64(10), Validators: []validator.Int64{int64validator.AtLeast(10)}},
			"data_disks": schema.ListNestedAttribute{
				MarkdownDescription: "Extra disks that every VM is launched with.", Optional: true, Validators: []validator.List{listvalidator.SizeAtLeast(1)},
				NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{
					"size_gb":        schema.Int64Attribute{MarkdownDescription: "The size in GB.", Required: true, Validators: []validator.Int64{int64validator.AtLeast(1)}},
					"delete_with_vm": schema.BoolAttribute{MarkdownDescription: "Whether the disk goes when its VM does. `true` by default. A disk that stays goes on being billed, and Terraform does not know it.", Optional: true, Computed: true, Default: booldefault.StaticBool(true)},
				}},
			},
			"public_ip_type": schema.StringAttribute{MarkdownDescription: "The kind of public address each VM gets: `none` (the default), `dynamic` or `static`.", Optional: true, Computed: true, Default: stringdefault.StaticString(datadack.PublicIPNone),
				Validators: []validator.String{stringvalidator.OneOf(datadack.PublicIPNone, datadack.PublicIPDynamic, datadack.PublicIPStatic)}},
			"billing_cycle": schema.StringAttribute{MarkdownDescription: "How the VMs are billed: `hourly` (the default) or `monthly`. With `monthly` every VM that the group launches is charged for the month at once. Not every account may use hourly billing.", Optional: true, Computed: true,
				Default: stringdefault.StaticString(datadack.BillingHourly), Validators: []validator.String{stringvalidator.OneOf(datadack.BillingMonthly, datadack.BillingHourly)}},
			"version": schema.Int64Attribute{MarkdownDescription: "The version that this configuration made. It goes up with every change.", Computed: true},
		},
	}
}

func (r *templateResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var m templateModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, fw.CreateTimeout)
	defer cancel()
	fail := func(err error) { fw.AddError(&resp.Diagnostics, "create the launch template", err) }
	in, err := m.input(ctx, r.Client)
	if err != nil {
		fail(err)
		return
	}
	// The API's own answer to a name in use does not say what is wrong.
	rows, err := r.Client.LaunchTemplates.List(ctx)
	if err != nil {
		fail(err)
		return
	}
	for _, t := range rows {
		if t.Name == in.Name {
			resp.Diagnostics.AddAttributeError(path.Root("name"), "The name is in use",
				"The account has a launch template named "+in.Name+". Pick another name, or bring that one in with: terraform import <address> "+t.ID)
			return
		}
	}
	t, err := r.Client.LaunchTemplates.Create(ctx, in)
	if err != nil {
		fail(err)
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), t.ID)...)
	if err := m.from(ctx, r.Client, t); err != nil {
		fail(err)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

// find reads the default version. The row that the id belongs to may be
// deleted while the template goes on with others.
func (r *templateResource) find(ctx context.Context, m *templateModel) (*datadack.LaunchTemplate, error) {
	t, err := r.Client.LaunchTemplates.Default(ctx, m.ID.ValueString())
	if !datadack.IsNotFound(err) || m.Name.IsNull() {
		return t, err
	}
	rows, listErr := r.Client.LaunchTemplates.List(ctx)
	if listErr != nil {
		return nil, listErr
	}
	var other *datadack.LaunchTemplate
	for _, v := range rows {
		if v.Name != m.Name.ValueString() {
			continue
		}
		if v.Version == 1 {
			return nil, err // a new template with the old one's name
		}
		if other == nil || v.Version == v.DefaultVersion {
			other = &v
		}
	}
	if other == nil {
		return nil, err
	}
	m.ID = types.StringValue(other.ID)
	return other, nil
}

func (r *templateResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var m templateModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	t, err := r.find(ctx, &m)
	if datadack.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err == nil {
		err = m.from(ctx, r.Client, t)
	}
	if err != nil {
		fw.AddError(&resp.Diagnostics, "read the launch template", err)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *templateResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var m templateModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, fw.UpdateTimeout)
	defer cancel()
	in, err := m.input(ctx, r.Client)
	var t *datadack.LaunchTemplate
	if err == nil {
		t, err = r.Client.LaunchTemplates.CreateVersion(ctx, m.ID.ValueString(), in)
	}
	if err == nil {
		if err = r.Client.LaunchTemplates.SetDefault(ctx, m.ID.ValueString(), t.Version); err != nil && !datadack.IsUnsure(err) {
			// Nothing uses the new version, and the next apply makes it again.
			err = errors.Join(err, r.Client.LaunchTemplates.DeleteVersion(ctx, m.ID.ValueString(), t.Version))
		}
	}
	if err == nil {
		err = m.from(ctx, r.Client, t)
	}
	if err != nil {
		fw.AddError(&resp.Diagnostics, "update the launch template", err)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *templateResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var m templateModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, fw.DeleteTimeout)
	defer cancel()
	if err := r.Client.LaunchTemplates.Delete(ctx, m.ID.ValueString()); err != nil {
		fw.AddError(&resp.Diagnostics, "delete the launch template", err)
	}
}

func (*templateResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
