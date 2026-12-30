package iam

import (
	"context"

	datadack "github.com/DataDack/datadack-go"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	fw "github.com/DataDack/terraform-provider-datadack/internal/framework"
)

type userData struct{ fw.DataWithClient }

// NewUserData is the datadack_user data source.
func NewUserData() datasource.DataSource { return &userData{} }

type userModel struct {
	ID    types.String `tfsdk:"id"`
	Email types.String `tfsdk:"email"`
	Name  types.String `tfsdk:"name"`
}

func (*userData) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_user"
}

func (*userData) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Finds a member of the account by email address or id. People join an account by an invitation from the console, which they must accept themselves.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{MarkdownDescription: "The user's id. Give this or `email`.", Optional: true, Computed: true,
				Validators: []validator.String{stringvalidator.ExactlyOneOf(path.MatchRoot("id"), path.MatchRoot("email"))}},
			"email": schema.StringAttribute{MarkdownDescription: "The user's email address, in small letters. Give this or `id`.", Optional: true, Computed: true},
			"name":  fw.Found("The user's name."),
		},
	}
}

func (d *userData) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var m userModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	rows, err := d.Client.IAM.Users(ctx)
	if err != nil {
		fw.AddError(&resp.Diagnostics, "read the users", err)
		return
	}
	for _, v := range rows {
		if v.ID == m.ID.ValueString() || !m.Email.IsNull() && v.Email == m.Email.ValueString() {
			m = userModel{ID: types.StringValue(v.ID), Email: types.StringValue(v.Email), Name: types.StringValue(v.Name)}
			resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
			return
		}
	}
	resp.Diagnostics.AddError("Could not find the user", "The account has no member "+m.Email.ValueString()+m.ID.ValueString()+". Invite them in the console first.")
}

type policyData struct{ fw.DataWithClient }

// NewPolicyData is the datadack_iam_policy data source.
func NewPolicyData() datasource.DataSource { return &policyData{} }

type policyDataModel struct {
	ID          types.String `tfsdk:"id"`
	Name        types.String `tfsdk:"name"`
	Description types.String `tfsdk:"description"`
	Document    types.String `tfsdk:"document"`
	Managed     types.Bool   `tfsdk:"managed"`
}

func (*policyData) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_iam_policy"
}

func (*policyData) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Finds a policy by id or by name: one of the account, or one that DataDack has ready, such as `AdministratorAccess`, `PowerUserAccess`, `BillingAccess` or `ReadOnlyAccess`.",
		Attributes: map[string]schema.Attribute{
			"id":          fw.LookupID("policy"),
			"name":        fw.LookupName("policy"),
			"description": fw.Found("What the policy is for."),
			"document":    fw.Found("The policy as JSON."),
			"managed":     schema.BoolAttribute{MarkdownDescription: "Whether it belongs to DataDack.", Computed: true},
		},
	}
}

func (d *policyData) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var m policyDataModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var v *datadack.Policy
	var err error
	if m.Name.IsNull() {
		v, err = d.Client.IAM.GetPolicy(ctx, m.ID.ValueString())
	} else {
		var rows []datadack.Policy
		if rows, err = d.Client.IAM.Policies(ctx); err == nil {
			v, err = fw.One(rows, "policy", m.Name.ValueString(), func(v datadack.Policy) (string, string) { return v.Name, v.ID })
		}
	}
	if err != nil {
		fw.AddError(&resp.Diagnostics, "find the policy", err)
		return
	}
	m = policyDataModel{ID: types.StringValue(v.ID), Name: types.StringValue(v.Name), Description: fw.OptionalString(v.Description), Document: types.StringValue(v.Document), Managed: types.BoolValue(v.Managed)}
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}
