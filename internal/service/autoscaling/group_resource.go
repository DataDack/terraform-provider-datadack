package autoscaling

import (
	"context"
	"fmt"
	"slices"

	datadack "github.com/DataDack/datadack-go"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/objectvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/setplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	fw "github.com/DataDack/terraform-provider-datadack/internal/framework"
)

type groupResource struct{ fw.WithClient }

// NewGroup is the datadack_autoscaling_group resource.
func NewGroup() resource.Resource { return &groupResource{} }

var (
	_ fw.Resource                         = (*groupResource)(nil)
	_ resource.ResourceWithValidateConfig = (*groupResource)(nil)
	_ resource.ResourceWithModifyPlan     = (*groupResource)(nil)
)

// groupFields are the fields that the resource and the data source share.
type groupFields struct {
	ID                    types.String `tfsdk:"id"`
	Name                  types.String `tfsdk:"name"`
	Description           types.String `tfsdk:"description"`
	MinSize               types.Int64  `tfsdk:"min_size"`
	MaxSize               types.Int64  `tfsdk:"max_size"`
	DesiredSize           types.Int64  `tfsdk:"desired_size"`
	LaunchTemplateID      types.String `tfsdk:"launch_template_id"`
	LaunchTemplateVersion types.Int64  `tfsdk:"launch_template_version"`
	SubnetIDs             types.Set    `tfsdk:"subnet_ids"`
	MachineTypes          types.List   `tfsdk:"machine_types"`
	TargetGroupIDs        types.Set    `tfsdk:"target_group_ids"`
	HealthCheckType       types.String `tfsdk:"health_check_type"`
	HealthCheckGrace      types.Int64  `tfsdk:"health_check_grace_seconds"`
	Cooldown              types.Int64  `tfsdk:"cooldown_seconds"`
	MaxLifetime           types.Int64  `tfsdk:"max_vm_lifetime_seconds"`
	TerminationPolicies   types.List   `tfsdk:"termination_policies"`
	ZoneBalance           types.String `tfsdk:"zone_balance"`
	Region                types.String `tfsdk:"region"`
}

type groupModel struct {
	groupFields
	Refresh  *refreshModel  `tfsdk:"instance_refresh"`
	Timeouts timeouts.Value `tfsdk:"timeouts"`
}

type refreshModel struct {
	MinHealthy types.Int64 `tfsdk:"min_healthy_percent"`
	MaxHealthy types.Int64 `tfsdk:"max_healthy_percent"`
}

// from fills in what DataDack says about a group. The desired size is not
// among it, because scaling changes that.
func (m *groupFields) from(ctx context.Context, c *datadack.Client, g *datadack.AutoScalingGroup) error {
	names, err := fw.MachineTypeNames(ctx, c, g.MachineTypeIDs(), fw.Strings(m.MachineTypes))
	if err != nil {
		return err
	}
	// Any version's id names the template. The one that the files use stays.
	if had := m.LaunchTemplateID.ValueString(); had == "" || had != g.LaunchTemplateID {
		same, err := sameTemplate(ctx, c, had, g.LaunchTemplateID)
		if err != nil {
			return err
		}
		if !same {
			m.LaunchTemplateID = types.StringValue(g.LaunchTemplateID)
		}
	}
	m.ID = types.StringValue(g.ID)
	m.Name = types.StringValue(g.Name)
	m.Description = fw.OptionalString(g.Description)
	m.MinSize = types.Int64Value(int64(g.MinSize))
	m.MaxSize = types.Int64Value(int64(g.MaxSize))
	m.LaunchTemplateVersion = fw.OptionalInt(g.LaunchTemplateVersion)
	if g.SubnetIDs != nil {
		m.SubnetIDs = fw.SetOf(g.SubnetIDs)
	}
	m.MachineTypes = fw.ListOf(names)
	m.TargetGroupIDs = fw.SetOf(g.TargetGroupIDs)
	m.HealthCheckType = types.StringValue(datadack.HealthOfVM)
	if g.HealthCheckType == datadack.HealthOfTarget || g.HealthCheckType == "elb" {
		m.HealthCheckType = types.StringValue(datadack.HealthOfTarget)
	}
	m.HealthCheckGrace = types.Int64Value(int64(g.HealthCheckGraceS))
	m.Cooldown = types.Int64Value(int64(g.CooldownS))
	m.MaxLifetime = types.Int64Null()
	if g.MaxLifetimeS != nil {
		m.MaxLifetime = fw.OptionalInt(*g.MaxLifetimeS)
	}
	m.TerminationPolicies = fw.ListOf(g.TerminationPolicies)
	m.ZoneBalance = types.StringValue(g.ZoneBalance)
	m.Region = types.StringValue(g.Region)
	return nil
}

func sameTemplate(ctx context.Context, c *datadack.Client, a, b string) (bool, error) {
	if a == "" || b == "" {
		return a == b, nil
	}
	one, err := c.LaunchTemplates.Get(ctx, a)
	if datadack.IsNotFound(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	two, err := c.LaunchTemplates.Get(ctx, b)
	if datadack.IsNotFound(err) {
		return false, nil
	}
	return err == nil && one.Name == two.Name, err
}

func (*groupResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_autoscaling_group"
}

func (*groupResource) Updatable() []string {
	return []string{"description", "min_size", "max_size", "desired_size", "launch_template_id", "launch_template_version", "machine_types", "target_group_ids",
		"health_check_type", "health_check_grace_seconds", "cooldown_seconds", "max_vm_lifetime_seconds", "termination_policies", "zone_balance", "instance_refresh", "timeouts"}
}

func number(description string, byDefault int64) schema.Int64Attribute {
	return schema.Int64Attribute{MarkdownDescription: description, Optional: true, Computed: true, Default: int64default.StaticInt64(byDefault), Validators: []validator.Int64{int64validator.AtLeast(1)}}
}

func (*groupResource) Schema(ctx context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	oldest := fw.ListOf([]string{"OldestInstance"})
	resp.Schema = schema.Schema{
		MarkdownDescription: "A group that keeps a number of VMs running from a `datadack_launch_template`, and replaces those that fail. " +
			"`datadack_autoscaling_policy` and `datadack_autoscaling_schedule` change the number.\n\n" +
			"~> Every VM of the group is billed as its launch template says. Destroying the group deletes its VMs, with what is on them.",
		Attributes: map[string]schema.Attribute{
			"id":          fw.ID(),
			"name":        fw.Fixed("The group's name, 2 to 100 characters. The VMs' names begin with it.", fw.NameRules()...),
			"description": schema.StringAttribute{MarkdownDescription: "What the group is for.", Optional: true, Validators: []validator.String{stringvalidator.LengthBetween(1, 500)}},
			"min_size":    schema.Int64Attribute{MarkdownDescription: "The fewest VMs the group has.", Required: true, Validators: []validator.Int64{int64validator.AtLeast(0)}},
			"max_size":    schema.Int64Attribute{MarkdownDescription: "The most VMs the group has, and so the most you pay for.", Required: true, Validators: []validator.Int64{int64validator.AtLeast(1)}},
			"desired_size": schema.Int64Attribute{MarkdownDescription: "How many VMs the group has now. Leave it out when a policy or schedule scales the group: " +
				"the group then starts with `min_size`, and Terraform does not undo the scaling.", Optional: true, Validators: []validator.Int64{int64validator.AtLeast(0)}},
			"launch_template_id": schema.StringAttribute{MarkdownDescription: "The launch template of new VMs.", Required: true},
			"launch_template_version": schema.Int64Attribute{MarkdownDescription: "The template's version. The template's default version when left out. " +
				"Set it to `datadack_launch_template.<name>.version` to have the group follow the template and `instance_refresh` replace the VMs.", Optional: true, Validators: []validator.Int64{int64validator.AtLeast(1)}},
			"subnet_ids": schema.SetAttribute{MarkdownDescription: "The subnets the VMs are in. With subnets in several zones the VMs are spread over them. Changing it replaces the resource.",
				ElementType: types.StringType, Required: true, Validators: []validator.Set{setvalidator.SizeAtLeast(1)}, PlanModifiers: []planmodifier.Set{setplanmodifier.RequiresReplace()}},
			"machine_types": schema.ListAttribute{MarkdownDescription: "Names of machine types to use instead of the template's, the preferred one first. The next one is used when no host has room for the one before.",
				ElementType: types.StringType, Optional: true, Validators: []validator.List{listvalidator.SizeAtLeast(1), listvalidator.UniqueValues()}},
			"target_group_ids": fw.OptionalSet("The load balancer target groups that the VMs are added to."),
			"health_check_type": schema.StringAttribute{MarkdownDescription: "When a VM counts as failed and is replaced: `instance` (the default) when it does not run, `load_balancer` also when the health check of a target group fails.",
				Optional: true, Computed: true, Default: stringdefault.StaticString(datadack.HealthOfVM), Validators: []validator.String{stringvalidator.OneOf(datadack.HealthOfVM, datadack.HealthOfTarget)}},
			"health_check_grace_seconds": number("How long a new VM has before its health counts. 300 by default.", 300),
			"cooldown_seconds":           number("How long the group waits between two changes of its size. 300 by default.", 300),
			"max_vm_lifetime_seconds":    schema.Int64Attribute{MarkdownDescription: "Replaces every VM that is older than this. No limit when left out.", Optional: true, Validators: []validator.Int64{int64validator.AtLeast(1)}},
			"termination_policies": schema.ListAttribute{MarkdownDescription: "Which VM goes first when the group shrinks: `OldestInstance` (the default), `NewestInstance`, `OldestLaunchTemplate`, `ClosestToNextInstanceHour`, `AZRebalance` or `Default`. The next one decides when the one before does not.",
				ElementType: types.StringType, Optional: true, Computed: true, Default: listdefault.StaticValue(oldest), Validators: []validator.List{listvalidator.SizeAtLeast(1),
					listvalidator.ValueStringsAre(stringvalidator.OneOf("Default", "OldestInstance", "NewestInstance", "OldestLaunchTemplate", "ClosestToNextInstanceHour", "AZRebalance"))}},
			"zone_balance": schema.StringAttribute{MarkdownDescription: "`balanced_best_effort` (the default) uses another zone when one has no room. `balanced_only` waits for room, to keep the zones even.",
				Optional: true, Computed: true, Default: stringdefault.StaticString("balanced_best_effort"), Validators: []validator.String{stringvalidator.OneOf("balanced_best_effort", "balanced_only")}},
			"instance_refresh": schema.SingleNestedAttribute{
				MarkdownDescription: "Replaces the running VMs, a few at a time, when `launch_template_id`, `launch_template_version` or `machine_types` changes. Needs `launch_template_version`. " +
					"Without it only VMs launched later follow the change. Terraform starts the replacement and does not wait for its end; the console shows how it goes. If it fails, later plans warn about it.",
				Optional: true, Validators: []validator.Object{objectvalidator.AlsoRequires(path.MatchRoot("launch_template_version"))},
				Attributes: map[string]schema.Attribute{
					"min_healthy_percent": schema.Int64Attribute{MarkdownDescription: "How much of the group keeps running meanwhile. 90 by default. 100 needs room for one more VM: `max_size` above the group's size, and `max_healthy_percent` above 100.", Optional: true, Computed: true, Default: int64default.StaticInt64(90), Validators: []validator.Int64{int64validator.Between(1, 100)}},
					"max_healthy_percent": schema.Int64Attribute{MarkdownDescription: "Above 100, new VMs are launched before old ones go, but never more than `max_size` in all. 100 by default.", Optional: true, Computed: true, Default: int64default.StaticInt64(100), Validators: []validator.Int64{int64validator.Between(100, 200)}},
				},
			},
			"region":   fw.Computed("The region's code."),
			"timeouts": fw.TimeoutsWithUpdate(ctx),
		},
	}
}

func (*groupResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var low, high, want types.Int64
	var health types.String
	var targets types.Set
	for name, v := range map[string]any{"min_size": &low, "max_size": &high, "desired_size": &want, "health_check_type": &health, "target_group_ids": &targets} {
		resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root(name), v)...)
	}
	known := func(v types.Int64) bool { return !v.IsNull() && !v.IsUnknown() }
	if known(low) && known(high) && low.ValueInt64() > high.ValueInt64() {
		resp.Diagnostics.AddAttributeError(path.Root("min_size"), "The sizes do not fit", "min_size is above max_size.")
	}
	if known(want) && (known(low) && want.ValueInt64() < low.ValueInt64() || known(high) && want.ValueInt64() > high.ValueInt64()) {
		resp.Diagnostics.AddAttributeError(path.Root("desired_size"), "The sizes do not fit", "desired_size must be from min_size to max_size.")
	}
	if health.ValueString() == datadack.HealthOfTarget && targets.IsNull() {
		resp.Diagnostics.AddAttributeError(path.Root("health_check_type"), "No target group to ask", "health_check_type = \"load_balancer\" needs target_group_ids.")
	}
}

func (r *groupResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var m groupModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := fw.Limit(ctx, &resp.Diagnostics, fw.CreateTimeout, m.Timeouts.Create)
	defer cancel()
	fail := func(err error) { fw.AddError(&resp.Diagnostics, "create the auto scaling group", err) }
	machineTypes, err := fw.MachineTypeIDs(ctx, r.Client, fw.Strings(m.MachineTypes))
	if err != nil {
		fail(err)
		return
	}
	in := datadack.AutoScalingGroupCreate{Name: m.Name.ValueString(), Description: m.Description.ValueString(), MinSize: int(m.MinSize.ValueInt64()), MaxSize: int(m.MaxSize.ValueInt64()),
		DesiredSize: int(m.MinSize.ValueInt64()), LaunchTemplateID: m.LaunchTemplateID.ValueString(), LaunchTemplateVersion: int(m.LaunchTemplateVersion.ValueInt64()),
		SubnetIDs: fw.Strings(m.SubnetIDs), TargetGroupIDs: fw.Strings(m.TargetGroupIDs), HealthCheckType: m.HealthCheckType.ValueString(), HealthCheckGraceS: int(m.HealthCheckGrace.ValueInt64()),
		CooldownS: int(m.Cooldown.ValueInt64()), MaxLifetimeS: fw.Int(m.MaxLifetime), TerminationPolicies: fw.Strings(m.TerminationPolicies), ZoneBalance: m.ZoneBalance.ValueString()}
	if !m.DesiredSize.IsNull() {
		in.DesiredSize = int(m.DesiredSize.ValueInt64())
	}
	if len(machineTypes) > 0 {
		in.MachineTypeID = machineTypes[0]
	}
	g, err := r.Client.AutoScaling.Create(ctx, in)
	if err != nil {
		fail(err)
		return
	}
	// The group exists now, so whatever is wrong from here on is a warning. An
	// error would have the next apply delete it with all its VMs.
	planned := m.MachineTypes
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), g.ID)...)
	if err := m.from(ctx, r.Client, g); err != nil {
		fail(err)
		return
	}
	m.MachineTypes = planned
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
	if len(machineTypes) > 1 {
		if _, err := r.Client.AutoScaling.SetMachineTypes(ctx, g.ID, machineTypes); err != nil {
			resp.Diagnostics.AddWarning("The group has only its first machine type", err.Error()+"\n\nThe next apply adds the others.")
		}
	}
	if err := r.Client.AutoScaling.WaitForVMs(ctx, g.ID); err != nil {
		resp.Diagnostics.AddWarning("The group's VMs do not all run yet", err.Error()+"\n\nThe group is there and goes on trying by itself. The console shows its activity.")
	}
}

func (r *groupResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var m groupModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	g, err := r.Client.AutoScaling.Get(ctx, m.ID.ValueString())
	if datadack.IsNotFound(err) || err == nil && g.Status == "deleting" {
		resp.State.RemoveResource(ctx)
		return
	}
	if err == nil {
		err = m.from(ctx, r.Client, g)
	}
	if err != nil {
		fw.AddError(&resp.Diagnostics, "read the auto scaling group", err)
		return
	}
	if !m.DesiredSize.IsNull() {
		m.DesiredSize = types.Int64Value(int64(g.DesiredSize))
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
	if m.Refresh != nil {
		reportFailedRefresh(ctx, r.Client, g, &resp.Diagnostics)
	}
}

// reportFailedRefresh warns when the VMs did not follow the last change. A
// refresh goes on after the apply that started it, so only a later run can know.
func reportFailedRefresh(ctx context.Context, c *datadack.Client, g *datadack.AutoScalingGroup, diags *diag.Diagnostics) {
	refreshes, err := c.AutoScaling.Refreshes(ctx, g.ID)
	if err != nil {
		return // the group itself could be read, and this is only advice
	}
	var failed *datadack.Refresh
	for i, v := range refreshes {
		switch {
		case v.Version != g.LaunchTemplateVersion:
		case v.Status == "Failed":
			failed = &refreshes[i]
		case v.Running() || v.Status == "Successful":
			return
		}
	}
	if failed == nil {
		return
	}
	vms, err := c.AutoScaling.VMs(ctx, g.ID)
	if err != nil || !slices.ContainsFunc(vms, func(v datadack.GroupVM) bool { return v.Version != g.LaunchTemplateVersion }) {
		return
	}
	diags.AddWarning("The VMs of "+g.Name+" were not all replaced",
		fmt.Sprintf("Some still have an older version of the launch template than %d. DataDack stopped replacing them: %s.\n\n"+
			"Terraform does not start it again by itself. Remove the cause, then change the launch template once more or replace the VMs in the console.", g.LaunchTemplateVersion, failed.Reason))
}

// ModifyPlan stops before a change whose replacement of the VMs cannot begin.
// DataDack would accept it and give up only after the apply.
func (r *groupResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if r.Client == nil || req.State.Raw.IsNull() || req.Plan.Raw.IsNull() || fw.Replaces(ctx, r, req) {
		return
	}
	var m, old groupModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &old)...)
	if resp.Diagnostics.HasError() || m.Refresh == nil {
		return
	}
	changes := !m.LaunchTemplateID.Equal(old.LaunchTemplateID) || !m.LaunchTemplateVersion.Equal(old.LaunchTemplateVersion) || !m.MachineTypes.Equal(old.MachineTypes)
	low, high := m.Refresh.MinHealthy, m.Refresh.MaxHealthy
	if !changes || low.IsUnknown() || high.IsUnknown() || m.MaxSize.IsUnknown() || m.MinSize.IsUnknown() || m.DesiredSize.IsUnknown() || low.ValueInt64() < 100 {
		return
	}
	size := m.DesiredSize.ValueInt64()
	if m.DesiredSize.IsNull() {
		g, err := r.Client.AutoScaling.Get(ctx, old.ID.ValueString())
		if err != nil {
			return // the apply reports it
		}
		size = min(max(int64(g.DesiredSize), m.MinSize.ValueInt64()), m.MaxSize.ValueInt64())
	}
	if size == 0 || high.ValueInt64() > 100 && size < m.MaxSize.ValueInt64() {
		return
	}
	resp.Diagnostics.AddAttributeError(path.Root("instance_refresh"), "The VMs cannot be replaced",
		fmt.Sprintf("This change replaces the VMs. With min_healthy_percent = 100 a new VM has to start before an old one goes, but there is no room for one: "+
			"the group has %d of at most %d VMs and max_healthy_percent is %d.\n\n"+
			"Set max_size above the group's size and max_healthy_percent above 100, or lower min_healthy_percent.", size, m.MaxSize.ValueInt64(), high.ValueInt64()))
}

func (r *groupResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var m, old groupModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &old)...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := fw.Limit(ctx, &resp.Diagnostics, fw.UpdateTimeout, m.Timeouts.Update)
	defer cancel()
	g, err := r.update(ctx, &m, &old)
	if err == nil {
		err = m.from(ctx, r.Client, g)
	}
	if err != nil {
		fw.AddError(&resp.Diagnostics, "update the auto scaling group", err)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *groupResource) update(ctx context.Context, m, old *groupModel) (*datadack.AutoScalingGroup, error) {
	id, api := old.ID.ValueString(), r.Client.AutoScaling
	template := fw.Changed(m.LaunchTemplateID, old.LaunchTemplateID)
	version := fw.Changed(m.LaunchTemplateVersion, old.LaunchTemplateVersion)
	machineTypes := fw.Changed(m.MachineTypes, old.MachineTypes)
	refresh := m.Refresh != nil && (template || version || machineTypes)
	if template || refresh {
		// The API changes no template while VMs are being replaced.
		if err := api.CancelRefreshes(ctx, id); err != nil {
			return nil, err
		}
	}
	description, lifetime, targets := m.Description.ValueString(), int(m.MaxLifetime.ValueInt64()), append([]string{}, fw.Strings(m.TargetGroupIDs)...)
	in := datadack.AutoScalingGroupUpdate{Description: &description, MinSize: fw.Int(m.MinSize), MaxSize: fw.Int(m.MaxSize), DesiredSize: fw.Int(m.DesiredSize),
		TargetGroupIDs: &targets, HealthCheckType: m.HealthCheckType.ValueString(), HealthCheckGraceS: fw.Int(m.HealthCheckGrace), CooldownS: fw.Int(m.Cooldown),
		TerminationPolicies: fw.Strings(m.TerminationPolicies), ZoneBalance: m.ZoneBalance.ValueString()}
	if fw.Changed(m.MaxLifetime, old.MaxLifetime) {
		in.MaxLifetimeS = &lifetime // 0 for no limit
	}
	// A refresh sets the version itself. Setting it here first would hide from
	// the next plan that a refresh did not start.
	if template || version && !refresh {
		n := int(m.LaunchTemplateVersion.ValueInt64())
		in.LaunchTemplateVersion = &n
	}
	if template {
		in.LaunchTemplateID = m.LaunchTemplateID.ValueString()
	}
	g, err := api.Update(ctx, id, in)
	if err != nil {
		return nil, err
	}
	if machineTypes {
		ids, err := fw.MachineTypeIDs(ctx, r.Client, fw.Strings(m.MachineTypes))
		if err != nil {
			return nil, err
		}
		if g, err = api.SetMachineTypes(ctx, id, ids); err != nil {
			return nil, err
		}
	}
	if !refresh {
		return g, nil
	}
	if _, err := api.StartRefresh(ctx, id, datadack.RefreshInput{Version: int(m.LaunchTemplateVersion.ValueInt64()), MinHealthyPercent: int(m.Refresh.MinHealthy.ValueInt64()),
		MaxHealthyPercent: int(m.Refresh.MaxHealthy.ValueInt64()), SkipMatching: !machineTypes}); err != nil {
		return nil, err
	}
	return api.Get(ctx, id)
}

func (r *groupResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var m groupModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := fw.Limit(ctx, &resp.Diagnostics, fw.DeleteTimeout, m.Timeouts.Delete)
	defer cancel()
	err := r.Client.AutoScaling.Delete(ctx, m.ID.ValueString())
	if err == nil {
		err = r.Client.AutoScaling.WaitGone(ctx, m.ID.ValueString())
	}
	if err != nil {
		fw.AddError(&resp.Diagnostics, "delete the auto scaling group", err)
	}
}

func (*groupResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
