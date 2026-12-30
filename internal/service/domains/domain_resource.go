// Package domains has the resources for the domains that an account owns.
package domains

import (
	"context"
	"regexp"

	datadack "github.com/DataDack/datadack-go"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	fw "github.com/DataDack/terraform-provider-datadack/internal/framework"
)

type domainResource struct{ fw.WithClient }

// NewDomain is the datadack_domain resource.
func NewDomain() resource.Resource { return &domainResource{} }

var _ fw.Resource = (*domainResource)(nil)

type domainModel struct {
	ID          types.String `tfsdk:"id"`
	Name        types.String `tfsdk:"name"`
	Status      types.String `tfsdk:"status"`
	RecordType  types.String `tfsdk:"verification_record_type"`
	RecordName  types.String `tfsdk:"verification_record_name"`
	RecordValue types.String `tfsdk:"verification_record_value"`
	CNAMETarget types.String `tfsdk:"cname_target"`
	Address     types.String `tfsdk:"ip_address"`
}

func (m *domainModel) from(v *datadack.Domain) {
	m.ID, m.Name, m.Status = types.StringValue(v.Name), types.StringValue(v.Name), types.StringValue(v.Status)
	m.RecordType, m.RecordName, m.RecordValue = types.StringValue(v.Verification.Type), types.StringValue(v.Verification.Name), types.StringValue(v.Verification.Value)
	m.CNAMETarget, m.Address = fw.OptionalString(v.Routing.CNAMETarget), fw.OptionalString(v.Routing.Address)
}

func (*domainResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_domain"
}

func (*domainResource) Updatable() []string { return nil }

func (*domainResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Adds a domain that you own to the account. Once a DNS record has proved that it is yours, you can use it and every name below it.\n\n" +
			"DataDack does not host DNS. Create the record where the domain's DNS is, which Terraform can do with that provider, " +
			"and wait for DataDack to find it with a `datadack_domain_verification`.",
		Attributes: map[string]schema.Attribute{
			"id": fw.Computed("The domain."),
			"name": fw.Fixed("The domain, such as `example.com`, in small letters.",
				stringvalidator.LengthAtMost(253), stringvalidator.RegexMatches(regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`), "must be a domain such as example.com, in small letters")),
			"status":                    schema.StringAttribute{MarkdownDescription: "`pending`, `verified`, or `failed` when DataDack has stopped looking for the record by itself.", Computed: true},
			"verification_record_type":  fw.Computed("The type of the DNS record that proves the ownership, `TXT`."),
			"verification_record_name":  fw.Computed("The full name of that record."),
			"verification_record_value": fw.Computed("What that record must contain."),
			"cname_target":              schema.StringAttribute{MarkdownDescription: "Where a CNAME record of a name below the domain must point for DataDack to serve it.", Computed: true},
			"ip_address":                schema.StringAttribute{MarkdownDescription: "The same for an A record of the domain itself, which cannot have a CNAME.", Computed: true},
		},
	}
}

func (r *domainResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var m domainModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	// The API answers with the one that is there, which something else may own.
	name := m.Name.ValueString()
	switch _, err := r.Client.Domains.Get(ctx, name); {
	case err == nil:
		resp.Diagnostics.AddAttributeError(path.Root("name"), "The account already has "+name,
			"Bring it in with: terraform import <address> "+name)
		return
	case !datadack.IsNotFound(err):
		fw.AddError(&resp.Diagnostics, "look for the domain", err)
		return
	}
	v, err := r.Client.Domains.Create(ctx, name)
	if err != nil {
		fw.AddError(&resp.Diagnostics, "add the domain", err)
		return
	}
	m.from(v)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *domainResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var m domainModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	v, err := r.Client.Domains.Get(ctx, m.ID.ValueString())
	if datadack.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		fw.AddError(&resp.Diagnostics, "read the domain", err)
		return
	}
	m.from(v)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

// Update is never called: another name replaces the domain.
func (*domainResource) Update(context.Context, resource.UpdateRequest, *resource.UpdateResponse) {}

func (r *domainResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var m domainModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.Client.Domains.Delete(ctx, m.ID.ValueString()); err != nil {
		fw.AddError(&resp.Diagnostics, "remove the domain", err)
	}
}

func (*domainResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
