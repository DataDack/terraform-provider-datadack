package compute

import (
	"context"

	datadack "github.com/DataDack/datadack-go"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"

	fw "github.com/DataDack/terraform-provider-datadack/internal/framework"
)

type sshKeyData struct{ fw.DataWithClient }

// NewSSHKeyData is the datadack_ssh_key data source.
func NewSSHKeyData() datasource.DataSource { return &sshKeyData{} }

func (*sshKeyData) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_ssh_key"
}

func (*sshKeyData) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Finds an SSH key by id or by name.",
		Attributes: map[string]schema.Attribute{
			"id":          fw.LookupID("SSH key"),
			"name":        fw.LookupName("SSH key"),
			"public_key":  fw.Found("The public key."),
			"fingerprint": fw.Found("A short form of the key."),
		},
	}
}

func (d *sshKeyData) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var m sshKeyModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var v *datadack.SSHKey
	var err error
	if m.Name.IsNull() {
		v, err = d.Client.SSHKeys.Get(ctx, m.ID.ValueString())
	} else {
		var rows []datadack.SSHKey
		if rows, err = d.Client.SSHKeys.List(ctx); err == nil {
			v, err = fw.One(rows, "SSH key", m.Name.ValueString(), func(v datadack.SSHKey) (string, string) { return v.Name, v.ID })
		}
	}
	if err != nil {
		fw.AddError(&resp.Diagnostics, "find the SSH key", err)
		return
	}
	m.from(v)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}
