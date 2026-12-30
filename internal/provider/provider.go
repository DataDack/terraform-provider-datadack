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

	"github.com/DataDack/terraform-provider-datadack/internal/service/apigateway"
	"github.com/DataDack/terraform-provider-datadack/internal/service/apps"
	"github.com/DataDack/terraform-provider-datadack/internal/service/autoscaling"
	"github.com/DataDack/terraform-provider-datadack/internal/service/compute"
	"github.com/DataDack/terraform-provider-datadack/internal/service/domains"
	"github.com/DataDack/terraform-provider-datadack/internal/service/firewall"
	"github.com/DataDack/terraform-provider-datadack/internal/service/iam"
	"github.com/DataDack/terraform-provider-datadack/internal/service/loadbalancer"
	"github.com/DataDack/terraform-provider-datadack/internal/service/monitoring"
	"github.com/DataDack/terraform-provider-datadack/internal/service/serverless"
	"github.com/DataDack/terraform-provider-datadack/internal/service/storage"
	"github.com/DataDack/terraform-provider-datadack/internal/service/vpc"
	"github.com/DataDack/terraform-provider-datadack/internal/service/vpn"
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
	// A VM waits 40 of these for its disks, which must be enough on a busy machine.
	return &datadackProvider{version: "test", poll: 50 * time.Millisecond, getenv: func(k string) string { return env[k] }}
}

type settings struct {
	AccessKey types.String `tfsdk:"access_key"`
	Profile   types.String `tfsdk:"profile"`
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
			"profile": schema.StringAttribute{
				MarkdownDescription: "A sign-in saved on this computer with `ddc login --profile NAME`, or `DATADACK_PROFILE`. " +
					"It needs the [DataDack CLI](https://github.com/DataDack/cli) 0.3.4 or newer, and takes the account and the address from the profile. " +
					"`DATADACK_ACCESS_KEY` is ignored when this is set here.",
				Optional: true,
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
	profile := p.setting(d, "profile", "DATADACK_PROFILE", s.Profile)
	account := p.setting(d, "account_id", "DATADACK_ACCOUNT_ID", s.AccountID)
	endpoint := p.setting(d, "endpoint", "DATADACK_ENDPOINT", s.Endpoint)
	if d.HasError() {
		return
	}
	if !s.AccessKey.IsNull() && !s.Profile.IsNull() {
		d.AddAttributeError(path.Root("profile"), "Two ways to sign in", "Set access_key or profile, not both.")
		return
	}
	var credential datadack.Credential
	switch {
	// What the files say wins over the environment, and there a key over a profile.
	case profile != "" && (key == "" || !s.Profile.IsNull()):
		saved, err := datadack.OpenProfile(ctx, profile, endpoint, account)
		if err != nil {
			d.AddAttributeError(path.Root("profile"), "The DataDack CLI profile "+profile+" cannot be used", err.Error())
			return
		}
		credential, endpoint, account = saved, saved.Endpoint, saved.AccountID
	case key != "":
		k, err := datadack.NewAccessKey(key)
		if err != nil {
			d.AddAttributeError(path.Root("access_key"), "The DataDack access key is not valid", err.Error())
			return
		}
		credential = k
	default:
		d.AddAttributeError(path.Root("access_key"), "No DataDack sign-in",
			"Set the environment variable DATADACK_ACCESS_KEY to an access key from the console, under Security credentials. "+
				"On your own computer you can also run \"ddc login\" and set profile, or DATADACK_PROFILE, to the profile's name.")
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
		autoscaling.NewGroup,
		autoscaling.NewLaunchTemplate,
		autoscaling.NewPolicy,
		autoscaling.NewSchedule,
		compute.NewSSHKey,
		compute.NewVM,
		domains.NewDomain,
		domains.NewDomainVerification,
		firewall.NewIPSet,
		firewall.NewSecurityGroup,
		firewall.NewSecurityGroupRule,
		iam.NewAccessKey,
		iam.NewGroup,
		iam.NewGroupMembership,
		iam.NewPolicy,
		iam.NewPolicyAttachment,
		iam.NewRole,
		iam.NewRoleAssignment,
		loadbalancer.NewListener,
		loadbalancer.NewListenerRule,
		loadbalancer.NewLoadBalancer,
		loadbalancer.NewTargetGroup,
		loadbalancer.NewTargetGroupAttachment,
		monitoring.NewAlarm,
		monitoring.NewChannel,
		serverless.NewFunction,
		serverless.NewSchedule,
		serverless.NewURL,
		apigateway.NewAPI,
		apigateway.NewIntegration,
		apigateway.NewRoute,
		apigateway.NewAuthorizer,
		apigateway.NewDeployment,
		apigateway.NewStage,
		apigateway.NewKey,
		apigateway.NewUsagePlan,
		apps.NewApp,
		apps.NewHostname,
		apps.NewHostnameVerification,
		apps.NewCertificate,
		storage.NewDisk,
		storage.NewDiskAttachment,
		storage.NewSnapshotSchedule,
		storage.NewSnapshotScheduleAttachment,
		storage.NewVMSnapshot,
		vpc.NewNATGateway,
		vpc.NewNetworkACL,
		vpc.NewNetworkACLAssociation,
		vpc.NewNetworkACLRule,
		vpc.NewNetworkInterface,
		vpc.NewNetworkInterfaceAttachment,
		vpc.NewRoute,
		vpc.NewRouteTable,
		vpc.NewStaticIP,
		vpc.NewStaticIPAttachment,
		vpc.NewSubnet,
		vpc.NewVPC,
		vpc.NewVPCPeering,
		vpc.NewVPCPeeringAccepter,
		vpn.NewConnection,
		vpn.NewCustomerGateway,
		vpn.NewGateway,
		vpn.NewUser,
	}
}

func (*datadackProvider) DataSources(context.Context) []func() datasource.DataSource {
	return []func() datasource.DataSource{
		autoscaling.NewGroupData,
		autoscaling.NewLaunchTemplateData,
		compute.NewImageData,
		compute.NewMachineTypesData,
		compute.NewSSHKeyData,
		compute.NewVMData,
		firewall.NewIPSetData,
		firewall.NewManagedIPSetData,
		firewall.NewSecurityGroupData,
		iam.NewPolicyData,
		iam.NewUserData,
		loadbalancer.NewLoadBalancerData,
		loadbalancer.NewTargetGroupData,
		storage.NewDiskData,
		vpc.NewNATGatewayData,
		vpc.NewRouteTableData,
		vpc.NewStaticIPData,
		vpc.NewSubnetData,
		vpc.NewVPCData,
		vpc.NewZonesData,
	}
}
