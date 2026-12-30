package apps

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/pem"
	"regexp"

	datadack "github.com/DataDack/datadack-go"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/setplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	fw "github.com/DataDack/terraform-provider-datadack/internal/framework"
)

type hostnameModel struct {
	App         types.String `tfsdk:"app_id"`
	Hostname    types.String `tfsdk:"hostname"`
	Target      types.String `tfsdk:"cname_target"`
	RecordName  types.String `tfsdk:"verification_record_name"`
	RecordValue types.String `tfsdk:"verification_record_value"`
}

func (m *hostnameModel) from(v *datadack.AppHostname) {
	m.App, m.Hostname = types.StringValue(v.AppID), types.StringValue(v.Hostname)
	m.Target, m.RecordName, m.RecordValue = types.StringValue(v.DNS.Target), types.StringValue(v.DNS.TXTName), types.StringValue(v.DNS.TXTValue)
}

var hostnameRule = stringvalidator.RegexMatches(regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`), "must be a name such as www.example.com, in small letters")

// NewHostname is the datadack_app_hostname resource.
func NewHostname() resource.Resource {
	return &fw.Kind[hostnameModel]{TypeName: "app_hostname", What: "hostname", ImportAs: []string{"hostname"},
		Attrs: schema.Schema{
			MarkdownDescription: "A name of your own domain that serves a `datadack_app`, with a TLS certificate that DataDack gets and renews.\n\n" +
				"The app must have been deployed once. DataDack does not host DNS: create a CNAME record to `cname_target` where the domain's DNS is, " +
				"and also the TXT record, unless the account has the domain as a verified `datadack_domain`. " +
				"DataDack looks for the records by itself; a `datadack_app_hostname_verification` waits for that.",
			Attributes: map[string]schema.Attribute{
				"app_id":                    fw.Fixed("The id of the `datadack_app`."),
				"hostname":                  fw.Fixed("The name, such as `www.example.com`, in small letters.", stringvalidator.LengthAtMost(253), hostnameRule),
				"cname_target":              fw.Computed("Where the CNAME record of the hostname must point. For a domain itself, which cannot have a CNAME, use what your DNS calls ALIAS, ANAME or CNAME flattening."),
				"verification_record_name":  fw.Computed("The full name of the TXT record that proves the ownership."),
				"verification_record_value": fw.Computed("What that record must contain."),
			},
		},
		Make: func(ctx context.Context, c *datadack.Client, m *hostnameModel) (bool, error) {
			v, err := c.Apps.AddHostname(ctx, m.App.ValueString(), m.Hostname.ValueString())
			if err != nil {
				return false, err
			}
			m.from(v)
			return true, nil
		},
		Look: func(ctx context.Context, c *datadack.Client, m *hostnameModel) error {
			v, err := c.Apps.GetHostname(ctx, m.Hostname.ValueString())
			if err == nil {
				m.from(v)
			}
			return err
		},
		Drop: func(ctx context.Context, c *datadack.Client, m *hostnameModel) error {
			return c.Apps.RemoveHostname(ctx, m.Hostname.ValueString())
		},
	}
}

type verificationModel struct {
	Hostname types.String   `tfsdk:"hostname"`
	Timeouts timeouts.Value `tfsdk:"timeouts"`
}

// NewHostnameVerification is the datadack_app_hostname_verification resource.
func NewHostnameVerification() resource.Resource {
	return &fw.Kind[verificationModel]{TypeName: "app_hostname_verification", What: "verification", ImportAs: []string{"hostname"}, Fields: []string{"timeouts"},
		Attrs: schema.Schema{
			MarkdownDescription: "Waits until DataDack has found the DNS records of a `datadack_app_hostname` and serves it. It makes nothing, and destroying it does nothing.",
			Attributes: map[string]schema.Attribute{
				"hostname": fw.Fixed("The `hostname`. Add `depends_on` for the resources that create the DNS records."),
				"timeouts": timeouts.Attributes(context.Background(), timeouts.Opts{Create: true, CreateDescription: "How long to look for the records, such as `1h`. 20 minutes by default."}),
			},
		},
		Make: func(ctx context.Context, c *datadack.Client, m *verificationModel) (bool, error) {
			limit, diags := m.Timeouts.Create(ctx, fw.CreateTimeout)
			if diags.HasError() {
				return false, fw.Warning{Title: diags[0].Summary(), Detail: diags[0].Detail()}
			}
			ctx, cancel := context.WithTimeout(ctx, limit)
			defer cancel()
			_, err := c.Apps.WaitHostname(ctx, m.Hostname.ValueString())
			return err == nil, err
		},
		Look: func(ctx context.Context, c *datadack.Client, m *verificationModel) error {
			_, err := c.Apps.GetHostname(ctx, m.Hostname.ValueString())
			return err
		},
		Change: func(context.Context, *datadack.Client, *verificationModel) error { return nil },
		Drop:   func(context.Context, *datadack.Client, *verificationModel) error { return nil },
	}
}

type certificateModel struct {
	ID          types.String `tfsdk:"id"`
	Certificate types.String `tfsdk:"certificate"`
	Chain       types.String `tfsdk:"chain"`
	Key         types.String `tfsdk:"private_key"`
	Names       types.Set    `tfsdk:"names"`
	Issuer      types.String `tfsdk:"issuer"`
	Expires     types.String `tfsdk:"expires_at"`
	Fingerprint types.String `tfsdk:"fingerprint"`
}

func (m *certificateModel) from(v *datadack.Certificate) {
	m.ID, m.Names, m.Issuer = types.StringValue(v.ID), fw.SetOf(v.Names), types.StringValue(v.Issuer)
	m.Expires, m.Fingerprint = types.StringValue(v.Expires), types.StringValue(v.Fingerprint)
}

func (m *certificateModel) upload(ctx context.Context, c *datadack.Client) error {
	v, err := c.Domains.ImportCertificate(ctx, datadack.CertificateFiles{Certificate: m.Certificate.ValueString(), Chain: m.Chain.ValueString(), PrivateKey: m.Key.ValueString()})
	if err == nil {
		m.from(v)
	}
	return err
}

// fingerprint is that of the first certificate in a PEM text, as DataDack
// writes it, or nothing.
func fingerprint(text string) string {
	block, _ := pem.Decode([]byte(text))
	if block == nil {
		return ""
	}
	sum := sha256.Sum256(block.Bytes)
	return hex.EncodeToString(sum[:])
}

// anotherCertificate replaces the resource for another certificate only. The
// same one written differently, or with its chain, keeps its id in DataDack:
// destroying the "old" one would delete what was just uploaded.
func anotherCertificate(ctx context.Context, req planmodifier.StringRequest, resp *stringplanmodifier.RequiresReplaceIfFuncResponse) {
	var had types.String
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("fingerprint"), &had)...)
	resp.RequiresReplace = req.PlanValue.IsUnknown() || fingerprint(req.PlanValue.ValueString()) != had.ValueString()
}

// NewCertificate is the datadack_certificate resource.
func NewCertificate() resource.Resource {
	pemRule := stringvalidator.RegexMatches(regexp.MustCompile(`-----BEGIN `), "must be in PEM, which begins with -----BEGIN")
	return &fw.Kind[certificateModel]{TypeName: "certificate", What: "certificate", ImportAs: []string{"id"}, Fields: []string{"chain", "private_key"},
		Attrs: schema.Schema{
			MarkdownDescription: "A TLS certificate that you got elsewhere. DataDack serves it for the hostnames in it, and a `datadack_load_balancer_listener` can use it.\n\n" +
				"It must cover at least one `datadack_app_hostname` of the account. You do not need this for a hostname that DataDack may get a certificate for, which it does by itself. " +
				"Nothing renews an uploaded certificate: put the new one into the configuration before `expires_at`, and set `create_before_destroy`, so that there is always one.\n\n" +
				"The private key is in Terraform's state, so keep the state private.",
			Attributes: map[string]schema.Attribute{
				"id": fw.Computed("The certificate's id."),
				"certificate": schema.StringAttribute{MarkdownDescription: "The certificate in PEM. It may have its chain after it. Another certificate replaces the resource.", Required: true, Validators: []validator.String{pemRule},
					PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplaceIf(anotherCertificate, "Another certificate will destroy and recreate the resource.", "Another certificate will destroy and recreate the resource.")}},
				"chain":       schema.StringAttribute{MarkdownDescription: "The certificates between this one and the authority's, in PEM. Without them, some callers refuse the certificate.", Optional: true, Validators: []validator.String{pemRule}},
				"private_key": schema.StringAttribute{MarkdownDescription: "The certificate's key in PEM, without a password.", Required: true, Sensitive: true, Validators: []validator.String{pemRule}},
				"names": schema.SetAttribute{MarkdownDescription: "The hostnames in the certificate.", ElementType: types.StringType, Computed: true,
					PlanModifiers: []planmodifier.Set{setplanmodifier.UseStateForUnknown()}},
				"issuer":      fw.Computed("Who issued it."),
				"expires_at":  fw.Computed("When it expires, in UTC."),
				"fingerprint": fw.Computed("The SHA-256 of the certificate."),
			},
		},
		Make: func(ctx context.Context, c *datadack.Client, m *certificateModel) (bool, error) {
			err := m.upload(ctx, c)
			return err == nil, err
		},
		Look: func(ctx context.Context, c *datadack.Client, m *certificateModel) error {
			v, err := c.Domains.GetCertificate(ctx, m.ID.ValueString())
			if err == nil {
				m.from(v)
			}
			return err
		},
		Change: func(ctx context.Context, c *datadack.Client, m *certificateModel) error { return m.upload(ctx, c) },
		Drop: func(ctx context.Context, c *datadack.Client, m *certificateModel) error {
			return c.Domains.DeleteCertificate(ctx, m.ID.ValueString())
		},
	}
}
