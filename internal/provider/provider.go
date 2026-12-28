// Package provider is the DataDack provider: its settings and the list of what
// it offers.
package provider

import (
	"context"
	"os"
	"time"

	datadack "github.com/DataDack/datadack-go"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"

	"github.com/DataDack/terraform-provider-datadack/internal/service/compute"
	"github.com/DataDack/terraform-provider-datadack/internal/service/firewall"
	"github.com/DataDack/terraform-provider-datadack/internal/service/storage"
	"github.com/DataDack/terraform-provider-datadack/internal/service/vpc"
)

type datadackProvider struct {
	version string
	poll    time.Duration // the library's own when zero
	getenv  func(string) string
}

// New makes the provider for a release version.
func New(version string) func() provider.Provider {
	return func() provider.Provider { return &datadackProvider{version: version, getenv: os.Getenv} }
}

// NewForTests makes a provider with its own environment that looks often
// whether something is ready.
func NewForTests(env map[string]string) provider.Provider {
	return &datadackProvider{version: "test", poll: time.Millisecond, getenv: func(k string) string { return env[k] }}
}

type settings struct {
	AccessKey types.String `tfsdk:"access_key"`
	AccountID types.String `tfsdk:"account_id"`
	Endpoint  types.String `tfsdk:"endpoint"`
}

func (p *datadackProvider) Metadata(_ context.Context, _ provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName, resp.Version = "datadack", p.version
}

func (*datadackProvider) Schema(_ context.Context, _ provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manage [DataDack Cloud](https://datadack.cloud) with Terraform.",
		Attributes: map[string]schema.Attribute{
			"access_key": schema.StringAttribute{
				MarkdownDescription: "A DataDack access key. Set the environment variable `DATADACK_ACCESS_KEY` instead of writing the key in a file.",
				Optional:            true, Sensitive: true,
			},
			"account_id": schema.StringAttribute{
				MarkdownDescription: "The account to work in, or `DATADACK_ACCOUNT_ID`. Needed only when the key's owner belongs to several accounts.",
				Optional:            true,
			},
			"endpoint": schema.StringAttribute{
				MarkdownDescription: "The API's address, or `DATADACK_ENDPOINT`. `" + datadack.DefaultEndpoint + "` by default.",
				Optional:            true,
			},
		},
	}
}

func (p *datadackProvider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	var s settings
	resp.Diagnostics.Append(req.Config.Get(ctx, &s)...)
	if resp.Diagnostics.HasError() {
		return
	}
	d := &resp.Diagnostics
	key := p.setting(d, "access_key", "DATADACK_ACCESS_KEY", s.AccessKey)
	account := p.setting(d, "account_id", "DATADACK_ACCOUNT_ID", s.AccountID)
	endpoint := p.setting(d, "endpoint", "DATADACK_ENDPOINT", s.Endpoint)
	if d.HasError() {
		return
	}
	if key == "" {
		d.AddAttributeError(path.Root("access_key"), "No DataDack access key",
			"Set the environment variable DATADACK_ACCESS_KEY. You create access keys in the DataDack console, under Security credentials.")
		return
	}
	credential, err := datadack.NewAccessKey(key)
	if err != nil {
		d.AddAttributeError(path.Root("access_key"), "The DataDack access key is not valid", err.Error())
		return
	}
	c, err := datadack.New(datadack.Config{
		Credential: credential, Endpoint: endpoint, AccountID: account, PollInterval: p.poll,
		UserAgent: "terraform-provider-datadack/" + p.version + " terraform/" + req.TerraformVersion,
		Debug:     func(line string) { tflog.Debug(ctx, line) },
		Note:      func(line string) { tflog.Warn(ctx, line) },
	})
	if err != nil {
		d.AddAttributeError(path.Root("endpoint"), "The DataDack provider's settings are not valid", err.Error())
		return
	}
	resp.ResourceData, resp.DataSourceData = c, c
}

// setting reads a value from the configuration, else from the environment.
func (p *datadackProvider) setting(d *diag.Diagnostics, name, env string, v types.String) string {
	if v.IsUnknown() {
		d.AddAttributeError(path.Root(name), "This setting must be known before the plan",
			"It depends on something that does not exist yet. Use a fixed value, or the environment variable "+env+".")
		return ""
	}
	if !v.IsNull() {
		return v.ValueString()
	}
	return p.getenv(env)
}

func (*datadackProvider) Resources(context.Context) []func() resource.Resource {
	return []func() resource.Resource{
		compute.NewSSHKey,
		compute.NewVM,
		firewall.NewSecurityGroup,
		firewall.NewSecurityGroupRule,
		storage.NewDisk,
		storage.NewDiskAttachment,
		vpc.NewStaticIP,
		vpc.NewStaticIPAttachment,
		vpc.NewSubnet,
		vpc.NewVPC,
	}
}

func (*datadackProvider) DataSources(context.Context) []func() datasource.DataSource {
	return []func() datasource.DataSource{
		compute.NewImageData,
		compute.NewMachineTypesData,
		compute.NewSSHKeyData,
		compute.NewVMData,
		firewall.NewSecurityGroupData,
		storage.NewDiskData,
		vpc.NewStaticIPData,
		vpc.NewSubnetData,
		vpc.NewVPCData,
		vpc.NewZonesData,
	}
}
