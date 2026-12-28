// Package firewall holds security groups and their rules.
package firewall

import (
	"context"

	datadack "github.com/DataDack/datadack-go"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	fw "github.com/DataDack/terraform-provider-datadack/internal/framework"
)

type groupResource struct{ fw.WithClient }

// NewSecurityGroup is the datadack_security_group resource.
func NewSecurityGroup() resource.Resource { return &groupResource{} }

var _ fw.Resource = (*groupResource)(nil)

type groupModel struct {
	ID          types.String `tfsdk:"id"`
	Name        types.String `tfsdk:"name"`
	Description types.String `tfsdk:"description"`
	VPCID       types.String `tfsdk:"vpc_id"`
}

func (m *groupModel) from(v *datadack.SecurityGroup) {
	m.ID = types.StringValue(v.ID)
	m.Name = types.StringValue(v.Name)
	m.Description = types.StringValue(v.Description)
	m.VPCID = fw.OptionalString(v.VPCID)
}

func (*groupResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_security_group"
}

func (*groupResource) Updatable() []string { return []string{"name", "description"} }

func (*groupResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "A set of firewall rules for the resources it is attached to. Add the rules with `datadack_security_group_rule`.\n\n" +
			"~> **A group made by Terraform starts with no rules at all**, so it allows nothing in or out. " +
			"In the console, DataDack adds a rule that allows all outbound traffic. This provider removes that rule, " +
			"so that the rules in your files are all the rules there are. Most groups need the outbound rule from the example.",
		Attributes: map[string]schema.Attribute{
			"id": fw.ID(),
			"name": schema.StringAttribute{
				MarkdownDescription: "The group's name, 2 to 100 characters. It must be the only one with this name in its VPC.",
				Required:            true,
				Validators:          fw.NameRules(),
			},
			"description": schema.StringAttribute{
				MarkdownDescription: "What the group is for. DataDack can replace a description but not empty it, so removing this line keeps the last one.",
				Optional:            true, Computed: true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
				Validators:    []validator.String{stringvalidator.LengthAtLeast(1)},
			},
			"vpc_id": schema.StringAttribute{
				MarkdownDescription: "The VPC the group is for. Leave it out for a group that belongs to no VPC. Changing it replaces the resource.",
				Optional:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
		},
	}
}

func (r *groupResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var m groupModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	v, err := r.Client.SecurityGroups.Create(ctx, datadack.SecurityGroupCreate{
		Name: m.Name.ValueString(), Description: m.Description.ValueString(), VPCID: m.VPCID.ValueString(),
	})
	if err != nil {
		fw.AddError(&resp.Diagnostics, "create the security group", err)
		return
	}
	m.from(v)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
	for _, rule := range v.Rules {
		if err := r.Client.SecurityGroups.DeleteRule(ctx, v.ID, rule.ID); err != nil {
			fw.AddError(&resp.Diagnostics, "remove the rule that DataDack gave the new security group", err)
			return
		}
	}
}

func (r *groupResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var m groupModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	v, err := r.Client.SecurityGroups.Get(ctx, m.ID.ValueString())
	if datadack.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		fw.AddError(&resp.Diagnostics, "read the security group", err)
		return
	}
	m.from(v)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *groupResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var m groupModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	v, err := r.Client.SecurityGroups.Update(ctx, m.ID.ValueString(), datadack.SecurityGroupUpdate{
		Name: m.Name.ValueString(), Description: m.Description.ValueString(),
	})
	if err != nil {
		fw.AddError(&resp.Diagnostics, "update the security group", err)
		return
	}
	m.from(v)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *groupResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var m groupModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.Client.SecurityGroups.Delete(ctx, m.ID.ValueString()); err != nil {
		fw.AddError(&resp.Diagnostics, "delete the security group", err)
	}
}

func (*groupResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
