// Package compute holds virtual machines and what they are made from: SSH keys,
// machine types and images.
package compute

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

type sshKeyResource struct{ fw.WithClient }

// NewSSHKey is the datadack_ssh_key resource.
func NewSSHKey() resource.Resource { return &sshKeyResource{} }

var _ fw.Resource = (*sshKeyResource)(nil)

type sshKeyModel struct {
	ID          types.String `tfsdk:"id"`
	Name        types.String `tfsdk:"name"`
	PublicKey   types.String `tfsdk:"public_key"`
	Fingerprint types.String `tfsdk:"fingerprint"`
}

func (m *sshKeyModel) from(v *datadack.SSHKey) {
	m.ID = types.StringValue(v.ID)
	m.Name = types.StringValue(v.Name)
	m.PublicKey = types.StringValue(v.PublicKey)
	m.Fingerprint = types.StringValue(v.Fingerprint)
}

func (*sshKeyResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_ssh_key"
}

func (*sshKeyResource) Updatable() []string { return nil }

var publicKey = regexp.MustCompile(`^(ssh-|ecdsa-|sk-)[^\s]+ [^\s]+`)

func (*sshKeyResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "A public SSH key that Linux VMs can be created with.\n\n" +
			"An account can hold a key only once. For one that it has already, use the `datadack_ssh_key` data source or import it.\n\n" +
			"~> **Changing a key replaces every `datadack_vm` that uses it**, also when only the name or the comment changes, because the new key has a new id. " +
			"To keep those VMs, add `lifecycle { ignore_changes = [ssh_key_id] }` to them.",
		Attributes: map[string]schema.Attribute{
			"id":   fw.ID(),
			"name": fw.Fixed("The key's name, 2 to 100 characters.", fw.NameRules()...),
			"public_key": fw.Fixed("The public key, as in an `id_ed25519.pub` file. Never put a private key here.",
				stringvalidator.RegexMatches(publicKey, "must be a public key such as \"ssh-ed25519 AAAA…\"")),
			"fingerprint": fw.Computed("A short form of the key, to compare keys with."),
		},
	}
}

func (r *sshKeyResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var m sshKeyModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	v, err := r.Client.SSHKeys.Create(ctx, datadack.SSHKeyCreate{Name: m.Name.ValueString(), PublicKey: m.PublicKey.ValueString()})
	if datadack.IsConflict(err) {
		resp.Diagnostics.AddError("The account has this SSH key already", err.Error()+
			"\n\nImport it with the id in the message, or use the datadack_ssh_key data source.")
		return
	}
	if err != nil {
		fw.AddError(&resp.Diagnostics, "create the SSH key", err)
		return
	}
	m.from(v)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *sshKeyResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var m sshKeyModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	v, err := r.Client.SSHKeys.Get(ctx, m.ID.ValueString())
	if datadack.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		fw.AddError(&resp.Diagnostics, "read the SSH key", err)
		return
	}
	m.from(v)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

// Update is never called: every field replaces the key.
func (*sshKeyResource) Update(context.Context, resource.UpdateRequest, *resource.UpdateResponse) {}

func (r *sshKeyResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var m sshKeyModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.Client.SSHKeys.Delete(ctx, m.ID.ValueString()); err != nil {
		fw.AddError(&resp.Diagnostics, "delete the SSH key", err)
	}
}

func (*sshKeyResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
