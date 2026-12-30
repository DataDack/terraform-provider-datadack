package domains

import (
	"context"

	datadack "github.com/DataDack/datadack-go"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	fw "github.com/DataDack/terraform-provider-datadack/internal/framework"
)

type verificationResource struct{ fw.WithClient }

// NewDomainVerification is the datadack_domain_verification resource.
func NewDomainVerification() resource.Resource { return &verificationResource{} }

var _ fw.Resource = (*verificationResource)(nil)

type verificationModel struct {
	ID       types.String   `tfsdk:"id"`
	Domain   types.String   `tfsdk:"domain"`
	Timeouts timeouts.Value `tfsdk:"timeouts"`
}

func (*verificationResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_domain_verification"
}

func (*verificationResource) Updatable() []string { return []string{"timeouts"} }

func (*verificationResource) Schema(ctx context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Waits until DataDack has found the DNS record of a `datadack_domain`. It makes nothing: " +
			"whatever needs the domain to be verified can depend on it. Destroying it does nothing, and the domain stays verified.",
		Attributes: map[string]schema.Attribute{
			"id":       fw.Computed("The domain."),
			"domain":   fw.Fixed("The domain's `name`. Add `depends_on` for the resource that creates the DNS record."),
			"timeouts": timeouts.Attributes(ctx, timeouts.Opts{Create: true, CreateDescription: "How long to look for the record, such as `1h`. 20 minutes by default."}),
		},
	}
}

func (r *verificationResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var m verificationModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	limited, cancel := fw.Limit(ctx, &resp.Diagnostics, fw.CreateTimeout, m.Timeouts.Create)
	defer cancel()
	if _, err := r.Client.Domains.WaitVerified(limited, m.Domain.ValueString()); err != nil {
		fw.AddError(&resp.Diagnostics, "verify the domain", err)
		return
	}
	m.ID = m.Domain
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *verificationResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var m verificationModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	v, err := r.Client.Domains.Get(ctx, m.ID.ValueString())
	if err != nil && !datadack.IsNotFound(err) {
		fw.AddError(&resp.Diagnostics, "read the domain", err)
		return
	}
	if err != nil || v.Status != datadack.StatusVerified {
		resp.State.RemoveResource(ctx)
		return
	}
	m.Domain = m.ID
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

// Update only remembers another time limit.
func (*verificationResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var m verificationModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

// Delete has nothing to undo.
func (*verificationResource) Delete(context.Context, resource.DeleteRequest, *resource.DeleteResponse) {
}

func (*verificationResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
