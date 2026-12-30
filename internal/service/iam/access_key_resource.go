package iam

import (
	"context"
	"regexp"
	"time"

	datadack "github.com/DataDack/datadack-go"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/setplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	fw "github.com/DataDack/terraform-provider-datadack/internal/framework"
)

type accessKeyResource struct{ fw.WithClient }

// NewAccessKey is the datadack_access_key resource.
func NewAccessKey() resource.Resource { return &accessKeyResource{} }

var _ fw.Resource = (*accessKeyResource)(nil)

type accessKeyModel struct {
	ID        types.String `tfsdk:"id"`
	UserID    types.String `tfsdk:"user_id"`
	Name      types.String `tfsdk:"name"`
	Scopes    types.Set    `tfsdk:"scopes"`
	ExpiresAt types.String `tfsdk:"expires_at"`
	Enabled   types.Bool   `tfsdk:"enabled"`
	KeyID     types.String `tfsdk:"access_key_id"`
	Secret    types.String `tfsdk:"secret_access_key"`
}

func (m *accessKeyModel) from(v *datadack.UserAccessKey) {
	m.ID, m.UserID, m.Name = types.StringValue(v.ID), types.StringValue(v.UserID), types.StringValue(v.Name)
	m.Scopes, m.Enabled, m.KeyID = fw.SetOf(v.Scopes), types.BoolValue(v.Active), types.StringValue(v.KeyID)
	// The same moment can be written in several ways: keep the one that is there.
	if had, err := time.Parse(time.RFC3339, m.ExpiresAt.ValueString()); err != nil || !had.Equal(v.Expires) {
		m.ExpiresAt = types.StringNull()
		if !v.Expires.IsZero() {
			m.ExpiresAt = types.StringValue(v.Expires.UTC().Format(time.RFC3339))
		}
	}
}

func (*accessKeyResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_access_key"
}

func (*accessKeyResource) Updatable() []string { return []string{"name", "enabled"} }

var (
	scope = regexp.MustCompile(`^([A-Za-z0-9_*-]+(:[A-Za-z0-9_*-]+){2}|([A-Za-z0-9_*-]+:)?[A-Za-z0-9_-]*\*)$`)
	// moment has whole seconds, which is all that DataDack keeps.
	moment = regexp.MustCompile(`^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(Z|[+-]\d\d:\d\d)$`)
)

func (*accessKeyResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "An access key, with which a program signs in as a user. It works in this account only.\n\n" +
			"~> **The secret is in the Terraform state**, as text that anyone who can read the state can use. Keep the state somewhere private, " +
			"and limit the key with `scopes` and `expires_at`. Destroying the resource deletes the key, and what uses it stops working.",
		Attributes: map[string]schema.Attribute{
			"id":      fw.ID(),
			"user_id": fw.Fixed("The user that the key signs in as. See the `datadack_user` data source."),
			"name":    fw.RequiredName("key"),
			"scopes": schema.SetAttribute{
				MarkdownDescription: "The actions that the key is limited to, such as `vm:instances:list` or `vm:*`. It can never do more than its user. " +
					"Without scopes it can do all that its user can. Changing them replaces the resource.",
				ElementType: types.StringType, Optional: true, PlanModifiers: []planmodifier.Set{setplanmodifier.RequiresReplace()},
				Validators: []validator.Set{setvalidator.SizeBetween(1, 100), setvalidator.ValueStringsAre(stringvalidator.RegexMatches(scope, "must be an action like vm:instances:list, or a pattern like vm:*"))},
			},
			"expires_at": fw.Replaced("When the key stops working, such as `2027-06-30T00:00:00Z`. Without it, it does not expire.",
				stringvalidator.RegexMatches(moment, "must be a time such as 2027-06-30T00:00:00Z")),
			"enabled":       schema.BoolAttribute{MarkdownDescription: "Whether the key works. True by default.", Optional: true, Computed: true, Default: booldefault.StaticBool(true)},
			"access_key_id": fw.Computed("The public part of the key."),
			"secret_access_key": schema.StringAttribute{MarkdownDescription: "The secret, which is all that a program needs, as in `DATADACK_ACCESS_KEY`. Empty for a key that was imported.",
				Computed: true, Sensitive: true, PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()}},
		},
	}
}

func (r *accessKeyResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var m accessKeyModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	in, enabled := datadack.UserAccessKeyCreate{Name: m.Name.ValueString(), Scopes: fw.Strings(m.Scopes)}, m.Enabled.ValueBool()
	if !m.ExpiresAt.IsNull() {
		var err error
		if in.Expires, err = time.Parse(time.RFC3339, m.ExpiresAt.ValueString()); err != nil {
			fw.AddError(&resp.Diagnostics, "read expires_at", err)
			return
		}
	}
	v, secret, err := r.Client.IAM.CreateAccessKey(ctx, m.UserID.ValueString(), in)
	if err != nil {
		fw.AddError(&resp.Diagnostics, "create the access key", err)
		return
	}
	m.from(v)
	m.Secret = types.StringValue(secret)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
	if enabled {
		return
	}
	if v, err = r.Client.IAM.UpdateAccessKey(ctx, v.UserID, v.ID, datadack.UserAccessKeyUpdate{Active: &enabled}); err != nil {
		fw.AddError(&resp.Diagnostics, "turn the access key off", err)
		return
	}
	m.from(v)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *accessKeyResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var m accessKeyModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	v, err := r.Client.IAM.GetAccessKey(ctx, m.UserID.ValueString(), m.ID.ValueString())
	if datadack.IsNotFound(err) || err == nil && v == nil { // the user has left, or the key is gone
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		fw.AddError(&resp.Diagnostics, "read the access key", err)
		return
	}
	m.from(v)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *accessKeyResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var m accessKeyModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	v, err := r.Client.IAM.UpdateAccessKey(ctx, m.UserID.ValueString(), m.ID.ValueString(), datadack.UserAccessKeyUpdate{Name: m.Name.ValueStringPointer(), Active: m.Enabled.ValueBoolPointer()})
	if err != nil {
		fw.AddError(&resp.Diagnostics, "update the access key", err)
		return
	}
	m.from(v)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *accessKeyResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var m accessKeyModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.Client.IAM.DeleteAccessKey(ctx, m.UserID.ValueString(), m.ID.ValueString()); err != nil {
		fw.AddError(&resp.Diagnostics, "delete the access key", err)
	}
}

func (*accessKeyResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	fw.ImportParts(ctx, req, resp, "user_id", "id")
}
