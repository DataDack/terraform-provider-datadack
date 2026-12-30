package iam

import (
	"context"

	datadack "github.com/DataDack/datadack-go"
	"github.com/hashicorp/terraform-plugin-framework-jsontypes/jsontypes"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	fw "github.com/DataDack/terraform-provider-datadack/internal/framework"
)

type policyResource struct{ fw.WithClient }

// NewPolicy is the datadack_iam_policy resource.
func NewPolicy() resource.Resource { return &policyResource{} }

var _ fw.Resource = (*policyResource)(nil)

type policyModel struct {
	ID          types.String `tfsdk:"id"`
	Name        types.String `tfsdk:"name"`
	Description types.String `tfsdk:"description"`
	// Document compares what the JSON means: DataDack does not keep its spaces
	// and order.
	Document jsontypes.Normalized `tfsdk:"document"`
}

func (m *policyModel) from(v *datadack.Policy) {
	m.ID, m.Name, m.Description = types.StringValue(v.ID), types.StringValue(v.Name), fw.OptionalString(v.Description)
	m.Document = jsontypes.NewNormalizedValue(v.Document)
}

func (*policyResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_iam_policy"
}

func (*policyResource) Updatable() []string { return []string{"name", "description", "document"} }

func (*policyResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "A policy: what may be done, and with what. It does nothing until a `datadack_iam_policy_attachment` gives it to a user, a group or a role.\n\n" +
			"DataDack has ready ones, such as ReadOnlyAccess. Find them with the `datadack_iam_policy` data source.",
		Attributes: map[string]schema.Attribute{
			"id":          fw.ID(),
			"name":        fw.RequiredName("policy"),
			"description": about("policy"),
			"document": schema.StringAttribute{
				MarkdownDescription: "The policy as JSON, best written with `jsonencode`. Each statement has an `Effect`, which is `Allow` or `Deny`, " +
					"an `Action` such as `vm:instances:list` or `vm:*`, and a `Resource`, where `*` is everything. A change counts at once for everyone who has the policy.",
				Required: true, CustomType: jsontypes.NormalizedType{},
			},
		},
	}
}

func (r *policyResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var m policyModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	v, err := r.Client.IAM.CreatePolicy(ctx, datadack.PolicyCreate{Name: m.Name.ValueString(), Description: m.Description.ValueString(), Document: m.Document.ValueString()})
	if err != nil {
		fw.AddError(&resp.Diagnostics, "create the policy", err)
		return
	}
	m.from(v)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *policyResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var m policyModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	v, err := r.Client.IAM.GetPolicy(ctx, m.ID.ValueString())
	if datadack.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		fw.AddError(&resp.Diagnostics, "read the policy", err)
		return
	}
	m.from(v)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *policyResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var m policyModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	description := m.Description.ValueString()
	v, err := r.Client.IAM.UpdatePolicy(ctx, m.ID.ValueString(), datadack.PolicyUpdate{Name: m.Name.ValueString(), Description: &description, Document: m.Document.ValueString()})
	if err != nil {
		fw.AddError(&resp.Diagnostics, "update the policy", err)
		return
	}
	m.from(v)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *policyResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var m policyModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.Client.IAM.DeletePolicy(ctx, m.ID.ValueString()); err != nil {
		fw.AddError(&resp.Diagnostics, "delete the policy", err)
	}
}

func (*policyResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
