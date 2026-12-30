package iam

import (
	"context"
	"slices"
	"strings"

	datadack "github.com/DataDack/datadack-go"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	fw "github.com/DataDack/terraform-provider-datadack/internal/framework"
)

// linkResource joins two things. Every field is an id, and replaces it.
type linkResource struct {
	fw.WithClient
	name, text, what string
	fields           map[string]schema.StringAttribute
	// parts are the fields in the order of the import id.
	parts []string
	// find reads the ids that the first part is joined to, of which own is the
	// one that belongs to this resource.
	find   func(s *datadack.IAM, ctx context.Context, v map[string]string) (ids []string, own string, err error)
	create func(s *datadack.IAM, ctx context.Context, v map[string]string) error
	remove func(s *datadack.IAM, ctx context.Context, v map[string]string) error
}

var _ fw.Resource = (*linkResource)(nil)

// NewRoleAssignment is the datadack_iam_role_assignment resource.
func NewRoleAssignment() resource.Resource {
	return &linkResource{
		name: "role_assignment", what: "the role to the user",
		text: "Gives a user a `datadack_iam_role`, with all its policies.\n\n" + defaultsEnd,
		fields: map[string]schema.StringAttribute{
			"user_id": fw.Fixed("The user, who is a member of the account. See the `datadack_user` data source."),
			"role_id": fw.Fixed("The role."),
		},
		parts: []string{"user_id", "role_id"},
		find: func(s *datadack.IAM, ctx context.Context, v map[string]string) ([]string, string, error) {
			rows, err := s.UserRoles(ctx, v["user_id"])
			return rows, v["role_id"], err
		},
		create: func(s *datadack.IAM, ctx context.Context, v map[string]string) error {
			return s.AssignRole(ctx, v["user_id"], v["role_id"])
		},
		remove: func(s *datadack.IAM, ctx context.Context, v map[string]string) error {
			return s.RevokeRole(ctx, v["user_id"], v["role_id"])
		},
	}
}

// NewGroupMembership is the datadack_iam_group_membership resource.
func NewGroupMembership() resource.Resource {
	return &linkResource{
		name: "group_membership", what: "the user to the group",
		text: "Puts a user into a `datadack_iam_group`, which gives them its policies. Other users of the group are left alone.\n\n" + defaultsEnd,
		fields: map[string]schema.StringAttribute{
			"group_id": fw.Fixed("The group."),
			"user_id":  fw.Fixed("The user, who is a member of the account. See the `datadack_user` data source."),
		},
		parts: []string{"group_id", "user_id"},
		find: func(s *datadack.IAM, ctx context.Context, v map[string]string) ([]string, string, error) {
			rows, err := s.GroupUsers(ctx, v["group_id"])
			return rows, v["user_id"], err
		},
		create: func(s *datadack.IAM, ctx context.Context, v map[string]string) error {
			return s.AddToGroup(ctx, v["group_id"], v["user_id"])
		},
		remove: func(s *datadack.IAM, ctx context.Context, v map[string]string) error {
			return s.RemoveFromGroup(ctx, v["group_id"], v["user_id"])
		},
	}
}

// NewPolicyAttachment is the datadack_iam_policy_attachment resource.
func NewPolicyAttachment() resource.Resource {
	kinds := []string{datadack.PrincipalUser, datadack.PrincipalGroup, datadack.PrincipalRole}
	principal := func(v map[string]string) (kind, id string) {
		for _, kind := range kinds {
			if id := v[kind+"_id"]; id != "" {
				return kind, id
			}
		}
		return "", ""
	}
	one := stringvalidator.ExactlyOneOf(path.MatchRoot("user_id"), path.MatchRoot("group_id"), path.MatchRoot("role_id"))
	return &linkResource{
		name: "policy_attachment", what: "the policy",
		text: "Gives a policy to a user, a group or a role. Other policies that they have are left alone.\n\n" + defaultsEnd,
		fields: map[string]schema.StringAttribute{
			"policy_id": fw.Fixed("The policy: a `datadack_iam_policy`, or one of DataDack from the data source of that name."),
			"user_id":   fw.Replaced("The user who gets it. Give this, `group_id` or `role_id`.", one),
			"group_id":  fw.Replaced("The group that gets it. Give this, `user_id` or `role_id`.", stringvalidator.LengthAtLeast(1)),
			"role_id":   fw.Replaced("The role that gets it. Give this, `user_id` or `group_id`.", stringvalidator.LengthAtLeast(1)),
		},
		find: func(s *datadack.IAM, ctx context.Context, v map[string]string) ([]string, string, error) {
			kind, id := principal(v)
			rows, err := s.AttachedPolicies(ctx, kind, id)
			return rows, v["policy_id"], err
		},
		create: func(s *datadack.IAM, ctx context.Context, v map[string]string) error {
			kind, id := principal(v)
			return s.AttachPolicy(ctx, kind, id, v["policy_id"])
		},
		remove: func(s *datadack.IAM, ctx context.Context, v map[string]string) error {
			kind, id := principal(v)
			return s.DetachPolicy(ctx, kind, id, v["policy_id"])
		},
	}
}

func (r *linkResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_iam_" + r.name
}

func (*linkResource) Updatable() []string { return nil }

func (r *linkResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{MarkdownDescription: r.text, Attributes: map[string]schema.Attribute{"id": fw.Computed("The ids of both, as for an import.")}}
	for name, a := range r.fields {
		resp.Schema.Attributes[name] = a
	}
}

// importID writes the id that ImportState reads.
func (r *linkResource) importID(v map[string]string) string {
	if r.parts == nil {
		for _, kind := range []string{"user", "group", "role"} {
			if id := v[kind+"_id"]; id != "" {
				return kind + "/" + id + "/" + v["policy_id"]
			}
		}
	}
	var ids []string
	for _, p := range r.parts {
		ids = append(ids, v[p])
	}
	return strings.Join(ids, "/")
}

func (r *linkResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	v := map[string]string{}
	for name := range r.fields {
		var id types.String
		resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root(name), &id)...)
		v[name] = id.ValueString()
	}
	if resp.Diagnostics.HasError() {
		return
	}
	id := r.importID(v)
	if err := r.create(r.Client.IAM, ctx, v); err != nil {
		if datadack.IsConflict(err) {
			resp.Diagnostics.AddError("This exists already", err.Error()+"\n\nTo manage it here, import it with the id "+id+".")
			return
		}
		fw.AddError(&resp.Diagnostics, "add "+r.what, err)
		return
	}
	resp.State.Raw = req.Plan.Raw
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), id)...)
}

func (r *linkResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	v := map[string]string{}
	for name := range r.fields {
		var id types.String
		resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root(name), &id)...)
		v[name] = id.ValueString()
	}
	if resp.Diagnostics.HasError() {
		return
	}
	ids, own, err := r.find(r.Client.IAM, ctx, v)
	if datadack.IsNotFound(err) || err == nil && !slices.Contains(ids, own) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		fw.AddError(&resp.Diagnostics, "read "+r.what, err)
	}
}

// Update is never called: every field replaces the resource.
func (*linkResource) Update(context.Context, resource.UpdateRequest, *resource.UpdateResponse) {}

func (r *linkResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	v := map[string]string{}
	for name := range r.fields {
		var id types.String
		resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root(name), &id)...)
		v[name] = id.ValueString()
	}
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.remove(r.Client.IAM, ctx, v); err != nil {
		fw.AddError(&resp.Diagnostics, "remove "+r.what, err)
	}
}

func (r *linkResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	fields := r.parts
	if fields == nil {
		kind, rest, _ := strings.Cut(req.ID, "/")
		if !slices.Contains([]string{"user", "group", "role"}, kind) {
			resp.Diagnostics.AddError("Not a valid import id", "Write it as user/USER_ID/POLICY_ID, group/GROUP_ID/POLICY_ID or role/ROLE_ID/POLICY_ID.")
			return
		}
		fields = []string{kind + "_id", "policy_id"}
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), req.ID)...)
		req.ID = rest
	} else {
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), req.ID)...)
	}
	fw.ImportParts(ctx, req, resp, fields...)
}
