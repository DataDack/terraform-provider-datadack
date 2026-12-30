// Package iam holds the resources that say who may do what in an account.
package iam

import (
	"context"

	datadack "github.com/DataDack/datadack-go"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	fw "github.com/DataDack/terraform-provider-datadack/internal/framework"
)

// defaultsEnd is what everybody who gives out a policy must know.
const defaultsEnd = "~> **The first policy replaces what the account role gives.** A member of the account can do what their account role allows, " +
	"such as admin or viewer, but only until a policy reaches them, be it directly, by a group or by a role. From then on the policies are all they have. " +
	"Owners of the account can always do everything."

func about(what string) schema.StringAttribute {
	return schema.StringAttribute{MarkdownDescription: "What the " + what + " is for, up to 255 characters.", Optional: true, Validators: []validator.String{stringvalidator.LengthBetween(1, 255)}}
}

// namedResource is a role or a group: a name that other things are joined to.
type namedResource struct {
	fw.WithClient
	kind, text string
	maxName    int
	create     func(*datadack.IAM, context.Context, datadack.NamedCreate) (named, error)
	read       func(*datadack.IAM, context.Context, string) (named, error)
	update     func(*datadack.IAM, context.Context, string, datadack.NamedUpdate) (named, error)
	remove     func(*datadack.IAM, context.Context, string) error
}

type named struct{ id, name, description string }

func roleOf(v *datadack.Role, err error) (named, error) {
	if err != nil {
		return named{}, err
	}
	return named{v.ID, v.Name, v.Description}, nil
}

func groupOf(v *datadack.UserGroup, err error) (named, error) {
	if err != nil {
		return named{}, err
	}
	return named{v.ID, v.Name, v.Description}, nil
}

// NewRole is the datadack_iam_role resource.
func NewRole() resource.Resource {
	return &namedResource{
		kind: "role", maxName: 50,
		text: "A role: a set of policies that is given to users as one. Put policies into it with `datadack_iam_policy_attachment`, " +
			"and give it to users with `datadack_iam_role_assignment`.\n\nThis is not the account role of a member, such as admin or viewer.",
		create: func(s *datadack.IAM, ctx context.Context, in datadack.NamedCreate) (named, error) {
			return roleOf(s.CreateRole(ctx, in))
		},
		read: func(s *datadack.IAM, ctx context.Context, id string) (named, error) {
			return roleOf(s.GetRole(ctx, id))
		},
		update: func(s *datadack.IAM, ctx context.Context, id string, in datadack.NamedUpdate) (named, error) {
			return roleOf(s.UpdateRole(ctx, id, in))
		},
		remove: (*datadack.IAM).DeleteRole,
	}
}

// NewGroup is the datadack_iam_group resource.
func NewGroup() resource.Resource {
	return &namedResource{
		kind: "group", maxName: 100,
		text: "A group of users, who all get the group's policies. Put users into it with `datadack_iam_group_membership`, " +
			"and give it policies with `datadack_iam_policy_attachment`.",
		create: func(s *datadack.IAM, ctx context.Context, in datadack.NamedCreate) (named, error) {
			return groupOf(s.CreateGroup(ctx, in))
		},
		read: func(s *datadack.IAM, ctx context.Context, id string) (named, error) {
			return groupOf(s.GetGroup(ctx, id))
		},
		update: func(s *datadack.IAM, ctx context.Context, id string, in datadack.NamedUpdate) (named, error) {
			return groupOf(s.UpdateGroup(ctx, id, in))
		},
		remove: (*datadack.IAM).DeleteGroup,
	}
}

var _ fw.Resource = (*namedResource)(nil)

type namedModel struct {
	ID          types.String `tfsdk:"id"`
	Name        types.String `tfsdk:"name"`
	Description types.String `tfsdk:"description"`
}

func (m *namedModel) from(v named) {
	m.ID, m.Name, m.Description = types.StringValue(v.id), types.StringValue(v.name), fw.OptionalString(v.description)
}

func (r *namedResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_iam_" + r.kind
}

func (*namedResource) Updatable() []string { return []string{"name", "description"} }

func (r *namedResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	name := fw.RequiredName(r.kind)
	if r.maxName != 100 {
		name.MarkdownDescription = "The " + r.kind + "'s name, 2 to 50 characters."
		name.Validators = []validator.String{stringvalidator.LengthBetween(2, r.maxName)}
	}
	resp.Schema = schema.Schema{
		MarkdownDescription: r.text,
		Attributes:          map[string]schema.Attribute{"id": fw.ID(), "name": name, "description": about(r.kind)},
	}
}

func (r *namedResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var m namedModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	v, err := r.create(r.Client.IAM, ctx, datadack.NamedCreate{Name: m.Name.ValueString(), Description: m.Description.ValueString()})
	if err != nil {
		fw.AddError(&resp.Diagnostics, "create the "+r.kind, err)
		return
	}
	m.from(v)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *namedResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var m namedModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	v, err := r.read(r.Client.IAM, ctx, m.ID.ValueString())
	if datadack.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		fw.AddError(&resp.Diagnostics, "read the "+r.kind, err)
		return
	}
	m.from(v)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *namedResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var m namedModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	description := m.Description.ValueString()
	v, err := r.update(r.Client.IAM, ctx, m.ID.ValueString(), datadack.NamedUpdate{Name: m.Name.ValueString(), Description: &description})
	if err != nil {
		fw.AddError(&resp.Diagnostics, "update the "+r.kind, err)
		return
	}
	m.from(v)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *namedResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var m namedModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.remove(r.Client.IAM, ctx, m.ID.ValueString()); err != nil {
		fw.AddError(&resp.Diagnostics, "delete the "+r.kind, err)
	}
}

func (*namedResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
