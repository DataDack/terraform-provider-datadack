// Package compute holds virtual machines and what they are made from: SSH keys,
// machine types and images.
package compute

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strings"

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

var (
	_ fw.Resource                     = (*sshKeyResource)(nil)
	_ resource.ResourceWithModifyPlan = (*sshKeyResource)(nil)
)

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
			"~> **An account can save a key only once, ever.** DataDack refuses a key that was deleted from the account before. " +
			"So a key's name cannot change, and after `terraform destroy` you need a new key. " +
			"For a key that you want to keep, use the `datadack_ssh_key` data source instead.",
		Attributes: map[string]schema.Attribute{
			"id":   fw.ID(),
			"name": fw.Fixed("The key's name, 2 to 100 characters.", fw.NameRules()...),
			"public_key": fw.Fixed("The public key, as in an `id_ed25519.pub` file. Never put a private key here.",
				stringvalidator.RegexMatches(publicKey, "must be a public key such as \"ssh-ed25519 AAAA…\"")),
			"fingerprint": fw.Computed("A short form of the key, to compare keys with."),
		},
	}
}

// material is the part of a key that DataDack tells keys apart by.
func material(key string) string {
	if parts := strings.Fields(key); len(parts) > 1 {
		return parts[1]
	}
	return key
}

// ModifyPlan stops a replacement that would delete the key and then fail to
// save it again.
func (r *sshKeyResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if !fw.Replaces(ctx, r, req) {
		return
	}
	var plan, state sshKeyModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if !resp.Diagnostics.HasError() && !plan.PublicKey.IsUnknown() && material(plan.PublicKey.ValueString()) == material(state.PublicKey.ValueString()) {
		resp.Diagnostics.AddError("The name and comment of an SSH key cannot change",
			"Terraform would have to delete the key and save it again, and DataDack refuses a key that the account had before. "+
				"Keep the name "+state.Name.String()+" and the same comment, or use a new key.")
	}
}

func (r *sshKeyResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var m sshKeyModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	v, err := r.Client.SSHKeys.Create(ctx, datadack.SSHKeyCreate{Name: m.Name.ValueString(), PublicKey: m.PublicKey.ValueString()})
	var ae *datadack.Error
	if errors.As(err, &ae) && ae.Status == http.StatusInternalServerError {
		detail := err.Error() + "\n\nThis is what DataDack answers when the account has had this key before, even if it was deleted. Use a new key."
		if rows, listErr := r.Client.SSHKeys.List(ctx); listErr == nil {
			for _, k := range rows {
				if material(k.PublicKey) == material(m.PublicKey.ValueString()) {
					detail = "The account has this key already, under the name \"" + k.Name + "\". To manage it here, import it with the id\n\n  " + k.ID
				}
			}
		}
		resp.Diagnostics.AddError("Could not create the SSH key", detail)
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
