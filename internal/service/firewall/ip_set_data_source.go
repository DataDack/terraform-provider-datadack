package firewall

import (
	"context"
	"fmt"

	datadack "github.com/DataDack/datadack-go"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	fw "github.com/DataDack/terraform-provider-datadack/internal/framework"
)

type ipSetData struct{ fw.DataWithClient }

// NewIPSetData is the datadack_ip_set data source.
func NewIPSetData() datasource.DataSource { return &ipSetData{} }

type ipSetFields struct {
	ID          types.String `tfsdk:"id"`
	Name        types.String `tfsdk:"name"`
	Description types.String `tfsdk:"description"`
	IPVersion   types.String `tfsdk:"ip_version"`
	CIDRs       types.Set    `tfsdk:"cidrs"`
}

func (*ipSetData) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_ip_set"
}

func (*ipSetData) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Finds one of the account's IP sets by id or by name.",
		Attributes: map[string]schema.Attribute{
			"id":          fw.LookupID("IP set"),
			"name":        fw.LookupName("IP set"),
			"description": fw.Found("What it is for."),
			"ip_version":  fw.Found("`ipv4` or `ipv6`."),
			"cidrs":       schema.SetAttribute{MarkdownDescription: "The networks in it.", ElementType: types.StringType, Computed: true},
		},
	}
}

func (d *ipSetData) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var m ipSetFields
	resp.Diagnostics.Append(req.Config.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var v *datadack.IPSet
	var err error
	if m.Name.IsNull() {
		v, err = d.Client.IPSets.Get(ctx, m.ID.ValueString())
	} else {
		var rows []datadack.IPSet
		if rows, err = d.Client.IPSets.List(ctx); err == nil {
			v, err = fw.One(rows, "IP set", m.Name.ValueString(), func(v datadack.IPSet) (string, string) { return v.Name, v.ID })
		}
	}
	if err != nil {
		fw.AddError(&resp.Diagnostics, "find the IP set", err)
		return
	}
	var cidrs []string
	for _, e := range v.Entries {
		cidrs = append(cidrs, e.CIDR)
	}
	m = ipSetFields{types.StringValue(v.ID), types.StringValue(v.Name), fw.OptionalString(v.Description), types.StringValue(v.IPVersion), fw.SetOf(cidrs)}
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

type managedIPSetData struct{ fw.DataWithClient }

// NewManagedIPSetData is the datadack_managed_ip_set data source.
func NewManagedIPSetData() datasource.DataSource { return &managedIPSetData{} }

type managedIPSetFields struct {
	ID         types.String `tfsdk:"id"`
	Slug       types.String `tfsdk:"slug"`
	Name       types.String `tfsdk:"name"`
	Owner      types.String `tfsdk:"owner"`
	IPVersion  types.String `tfsdk:"ip_version"`
	EntryCount types.Int64  `tfsdk:"entry_count"`
}

func (*managedIPSetData) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_managed_ip_set"
}

func (*managedIPSetData) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Finds a list of addresses that DataDack keeps up to date, such as those of a CDN, for `ip_set_id` of a `datadack_security_group_rule`.",
		Attributes: map[string]schema.Attribute{
			"id":          fw.Found("The set's id."),
			"slug":        schema.StringAttribute{MarkdownDescription: "The set's short name.", Required: true},
			"name":        fw.Found("The set's name."),
			"owner":       fw.Found("Whose addresses they are."),
			"ip_version":  fw.Found("`ipv4` or `ipv6`."),
			"entry_count": schema.Int64Attribute{MarkdownDescription: "How many networks are in it.", Computed: true},
		},
	}
}

func (d *managedIPSetData) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var m managedIPSetFields
	resp.Diagnostics.Append(req.Config.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	rows, err := d.Client.IPSets.Managed(ctx)
	for _, v := range rows {
		if v.Slug == m.Slug.ValueString() {
			m = managedIPSetFields{types.StringValue(v.ID), m.Slug, types.StringValue(v.Name), types.StringValue(v.Provider), types.StringValue(v.IPVersion), types.Int64Value(int64(v.EntryCount))}
			resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
			return
		}
	}
	if err == nil {
		err = fmt.Errorf("DataDack keeps no list with the slug %q", m.Slug.ValueString())
	}
	fw.AddError(&resp.Diagnostics, "find the managed IP set", err)
}
