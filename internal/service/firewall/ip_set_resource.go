package firewall

import (
	"context"
	"net/netip"

	datadack "github.com/DataDack/datadack-go"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	fw "github.com/DataDack/terraform-provider-datadack/internal/framework"
)

type ipSetResource struct{ fw.WithClient }

// NewIPSet is the datadack_ip_set resource.
func NewIPSet() resource.Resource { return &ipSetResource{} }

var _ fw.Resource = (*ipSetResource)(nil)

func (*ipSetResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_ip_set"
}

func (*ipSetResource) Updatable() []string { return []string{"name", "description", "entries"} }

func (r *ipSetResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var m ipSetModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	v, err := r.Client.IPSets.Get(ctx, m.ID.ValueString())
	if datadack.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		fw.AddError(&resp.Diagnostics, "read the IP set", err)
		return
	}
	m.from(v)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *ipSetResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var m ipSetModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.Client.IPSets.Delete(ctx, m.ID.ValueString()); err != nil {
		fw.AddError(&resp.Diagnostics, "delete the IP set", err)
	}
}

func (*ipSetResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

type ipSetModel struct {
	ID          types.String   `tfsdk:"id"`
	Name        types.String   `tfsdk:"name"`
	Description types.String   `tfsdk:"description"`
	IPVersion   types.String   `tfsdk:"ip_version"`
	Entries     []ipEntryModel `tfsdk:"entries"`
}

type ipEntryModel struct {
	CIDR    types.String `tfsdk:"cidr"`
	Comment types.String `tfsdk:"comment"`
}

func (m *ipSetModel) from(v *datadack.IPSet) {
	m.ID, m.Name, m.Description, m.IPVersion = types.StringValue(v.ID), types.StringValue(v.Name), fw.OptionalString(v.Description), types.StringValue(v.IPVersion)
	m.Entries = nil
	for _, e := range v.Entries {
		m.Entries = append(m.Entries, ipEntryModel{types.StringValue(e.CIDR), fw.OptionalString(e.Comment)})
	}
}

func (*ipSetResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "A named list of networks that `datadack_security_group_rule` can use as `ip_set_id`, in any VPC. A change here reaches every rule that uses it.\n\n" +
			"The list is complete: Terraform takes out networks that were added elsewhere. DataDack does not delete a set that a rule still uses.",
		Attributes: map[string]schema.Attribute{
			"id":          fw.ID(),
			"name":        fw.RequiredName("IP set"),
			"description": fw.Description("IP set"),
			"ip_version":  fw.Fixed("`ipv4` or `ipv6`. A set holds one kind.", stringvalidator.OneOf(datadack.IPv4, datadack.IPv6)),
			"entries": schema.SetNestedAttribute{MarkdownDescription: "The networks. A set may be empty.", Optional: true, Validators: []validator.Set{setvalidator.SizeAtLeast(1)},
				NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{
					"cidr":    schema.StringAttribute{MarkdownDescription: "A network, such as `192.0.2.0/24`. A single address ends in `/32`, or `/128` for IPv6.", Required: true, Validators: []validator.String{fw.CIDR()}},
					"comment": schema.StringAttribute{MarkdownDescription: "What it is, up to 200 characters.", Optional: true, Validators: []validator.String{stringvalidator.LengthBetween(1, 200)}},
				}}},
		},
	}
}

// ValidateConfig finds networks that the set cannot hold before anything is
// made.
func (*ipSetResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var version types.String
	var list types.Set
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("ip_version"), &version)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("entries"), &list)...)
	if resp.Diagnostics.HasError() || list.IsNull() || list.IsUnknown() {
		return
	}
	seen := map[string]bool{}
	for _, e := range list.Elements() {
		o, ok := e.(types.Object)
		if !ok || o.IsUnknown() {
			continue
		}
		c, ok := o.Attributes()["cidr"].(types.String)
		if !ok || c.IsUnknown() {
			continue
		}
		cidr := c.ValueString()
		if seen[cidr] {
			resp.Diagnostics.AddAttributeError(path.Root("entries"), "A network is there twice", cidr+" can be in the set only once.")
		}
		seen[cidr] = true
		if p, err := netip.ParsePrefix(cidr); err == nil && !version.IsUnknown() && p.Addr().Is4() != (version.ValueString() == datadack.IPv4) {
			resp.Diagnostics.AddAttributeError(path.Root("entries"), "Another kind of network", cidr+" cannot be in a set for "+version.ValueString()+".")
		}
	}
}

// fill makes a set hold exactly these entries. A changed comment is a new entry.
func (r *ipSetResource) fill(ctx context.Context, v *datadack.IPSet, want []ipEntryModel) (*datadack.IPSet, error) {
	missing := map[datadack.IPSetEntry]bool{}
	for _, e := range want {
		missing[datadack.IPSetEntry{CIDR: e.CIDR.ValueString(), Comment: e.Comment.ValueString()}] = true
	}
	var extra, renamed []string
	for _, e := range v.Entries {
		id := e.ID
		e.ID = ""
		if missing[e] {
			delete(missing, e)
			continue
		}
		extra = append(extra, id)
		for m := range missing {
			if m.CIDR == e.CIDR {
				extra, renamed = extra[:len(extra)-1], append(renamed, id)
				break
			}
		}
	}
	remove := func(ids []string) error {
		for _, id := range ids {
			if err := r.Client.IPSets.DeleteEntry(ctx, v.ID, id); err != nil {
				return err
			}
		}
		return nil
	}
	// The API skips a network that is there already, so one with a new comment
	// goes first. The others go last, so that rules never miss a network that
	// moves into another entry.
	if err := remove(renamed); err != nil {
		return nil, err
	}
	var add []datadack.IPSetEntry
	for e := range missing {
		add = append(add, e)
	}
	if len(add) > 0 {
		if err := r.Client.IPSets.AddEntries(ctx, v.ID, add); err != nil {
			return nil, err
		}
	}
	if err := remove(extra); err != nil {
		return nil, err
	}
	return r.Client.IPSets.Get(ctx, v.ID)
}

func (r *ipSetResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var m ipSetModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	v, err := r.Client.IPSets.Create(ctx, datadack.IPSetCreate{Name: m.Name.ValueString(), Description: m.Description.ValueString(), IPVersion: m.IPVersion.ValueString()})
	if err != nil {
		fw.AddError(&resp.Diagnostics, "create the IP set", err)
		return
	}
	want := m.Entries
	m.from(v)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
	if v, err = r.fill(ctx, v, want); err != nil {
		fw.AddError(&resp.Diagnostics, "fill the IP set", err)
		return
	}
	m.from(v)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *ipSetResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var m ipSetModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	v, err := r.Client.IPSets.Update(ctx, m.ID.ValueString(), datadack.IPSetUpdate{Name: m.Name.ValueString(), Description: m.Description.ValueString()})
	if err == nil {
		v, err = r.fill(ctx, v, m.Entries)
	}
	if err != nil {
		fw.AddError(&resp.Diagnostics, "update the IP set", err)
		return
	}
	m.from(v)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}
