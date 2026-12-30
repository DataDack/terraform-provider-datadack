// Package serverless holds functions, and what calls them.
package serverless

import (
	"context"
	"regexp"

	datadack "github.com/DataDack/datadack-go"
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/mapvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	fw "github.com/DataDack/terraform-provider-datadack/internal/framework"
)

type functionResource struct{ fw.WithClient }

// NewFunction is the datadack_function resource.
func NewFunction() resource.Resource { return &functionResource{} }

var (
	_ fw.Resource                     = (*functionResource)(nil)
	_ resource.ResourceWithModifyPlan = (*functionResource)(nil)
)

type functionModel struct {
	ID          types.String `tfsdk:"id"`
	Name        types.String `tfsdk:"name"`
	Description types.String `tfsdk:"description"`
	Runtime     types.String `tfsdk:"runtime"`
	Handler     types.String `tfsdk:"handler"`
	Files       types.Map    `tfsdk:"files"`
	Memory      types.Int64  `tfsdk:"memory_mb"`
	Timeout     types.Int64  `tfsdk:"timeout_seconds"`
	Storage     types.Int64  `tfsdk:"ephemeral_storage_mb"`
	Reserved    types.Int64  `tfsdk:"reserved_concurrency"`
	Environment types.Map    `tfsdk:"environment"`
	ARN         types.String `tfsdk:"arn"`
	SHA256      types.String `tfsdk:"code_sha256"`
}

// from reads all but the files. When the code is not the one that this resource
// deployed, the files are emptied, so that the plan deploys them again.
func (m *functionModel) from(v *datadack.Function) {
	m.ID, m.Name, m.Description = types.StringValue(v.Name), types.StringValue(v.Name), fw.OptionalString(v.Description)
	m.Runtime, m.Handler, m.ARN = types.StringValue(v.Runtime), types.StringValue(v.Handler), types.StringValue(v.ARN)
	m.Memory, m.Timeout = types.Int64Value(int64(v.MemoryMB)), types.Int64Value(int64(v.Timeout))
	m.Storage, m.Reserved = types.Int64Value(int64(max(v.StorageMB, 512))), types.Int64Value(int64(v.Reserved))
	m.Environment = texts(v.Environment)
	if m.SHA256.ValueString() != v.Code.SHA256 {
		m.Files = types.MapValueMust(types.StringType, map[string]attr.Value{})
	}
	m.SHA256 = types.StringValue(v.Code.SHA256)
}

// deployed is from for an answer to our own deployment, which keeps the files.
func (m *functionModel) deployed(v *datadack.Function) {
	m.SHA256 = types.StringValue(v.Code.SHA256)
	m.from(v)
}

func (m *functionModel) input() datadack.FunctionDeploy {
	return datadack.FunctionDeploy{Name: m.Name.ValueString(), Runtime: m.Runtime.ValueString(), Files: textMap(m.Files), FunctionConfig: datadack.FunctionConfig{
		Description: m.Description.ValueString(), Handler: m.Handler.ValueString(), MemoryMB: int(m.Memory.ValueInt64()), Timeout: int(m.Timeout.ValueInt64()),
		StorageMB: int(m.Storage.ValueInt64()), Reserved: int(m.Reserved.ValueInt64()), Environment: textMap(m.Environment)}}
}

// texts is null for an empty map, which the schema does not allow.
func texts(in map[string]string) types.Map {
	if len(in) == 0 {
		return types.MapNull(types.StringType)
	}
	out := map[string]attr.Value{}
	for k, v := range in {
		out[k] = types.StringValue(v)
	}
	return types.MapValueMust(types.StringType, out)
}

func textMap(in types.Map) map[string]string {
	out := map[string]string{}
	for k, v := range in.Elements() {
		out[k] = v.(types.String).ValueString()
	}
	return out
}

func (*functionResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_function"
}

func (*functionResource) Updatable() []string {
	return []string{"description", "runtime", "handler", "files", "memory_mb", "timeout_seconds", "ephemeral_storage_mb", "reserved_concurrency", "environment"}
}

func number(description string, byDefault, least, most int64) schema.Int64Attribute {
	return schema.Int64Attribute{MarkdownDescription: description, Optional: true, Computed: true, Default: int64default.StaticInt64(byDefault), Validators: []validator.Int64{int64validator.Between(least, most)}}
}

var (
	functionName = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)
	filePath     = regexp.MustCompile(`^[^/\\]+(/[^/\\]+)*$`)
)

func (*functionResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "A serverless function: a piece of code that runs when something calls it. " +
			"Call it from the web with a `datadack_function_url`, or again and again with a `datadack_function_schedule`.\n\n" +
			"The code is made of text files, which are part of the configuration. Code with packages that must be installed first, or in a container image, is not supported yet.\n\n" +
			"~> The values of `environment` are in the Terraform state as text that anyone who can read the state can see.",
		Attributes: map[string]schema.Attribute{
			"id":          fw.Computed("The function's name."),
			"name":        fw.Fixed("The function's name: up to 64 letters, digits, - and _.", stringvalidator.RegexMatches(functionName, "must be up to 64 letters, digits, - and _")),
			"description": schema.StringAttribute{MarkdownDescription: "What the function is for, up to 256 characters.", Optional: true, Validators: []validator.String{stringvalidator.LengthBetween(1, 256)}},
			"runtime":     schema.StringAttribute{MarkdownDescription: "The language and its version, such as `nodejs24.x`, as [the console](https://console.datadack.cloud/serverless/create) lists them.", Required: true, Validators: []validator.String{stringvalidator.LengthAtLeast(1)}},
			"handler":     schema.StringAttribute{MarkdownDescription: "What to call: the file without its ending, a dot and the name of the function in it, such as `index.handler`.", Required: true, Validators: []validator.String{stringvalidator.LengthAtLeast(1)}},
			"files": schema.MapAttribute{MarkdownDescription: "The texts of the files by their path. Read them from disk with `file`, as in `{ \"index.mjs\" = file(\"${path.module}/index.mjs\") }`. A change is live at once.",
				Required: true, ElementType: types.StringType, Validators: []validator.Map{mapvalidator.SizeAtLeast(1), mapvalidator.KeysAre(stringvalidator.RegexMatches(filePath, "must be a path such as lib/tools.mjs"))}},
			"memory_mb":            number("The memory of one run in MB, 128 to 10240. 128 by default.", 128, 128, 10240),
			"timeout_seconds":      number("How long a run may take, up to 900 seconds. 3 by default.", 3, 1, 900),
			"ephemeral_storage_mb": number("The space in `/tmp` in MB, 512 to 10240. 512 by default.", 512, 512, 10240),
			"reserved_concurrency": number("How many runs at once are kept for this function, which is also the most that it gets. 0, the default, is no such limit.", 0, 0, 100000),
			"environment":          schema.MapAttribute{MarkdownDescription: "Environment variables, 4 KB in all.", Optional: true, ElementType: types.StringType, Validators: []validator.Map{mapvalidator.SizeAtLeast(1)}},
			"arn":                  fw.Computed("The name that AWS tools know it by."),
			"code_sha256":          schema.StringAttribute{MarkdownDescription: "A checksum of the code that runs.", Computed: true},
		},
	}
}

// ModifyPlan says that new code has another checksum, and that the same code
// does not.
func (*functionResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.State.Raw.IsNull() || req.Plan.Raw.IsNull() {
		return
	}
	var had, will functionModel
	resp.Diagnostics.Append(req.State.Get(ctx, &had)...)
	resp.Diagnostics.Append(req.Plan.Get(ctx, &will)...)
	if !resp.Diagnostics.HasError() && !newCode(&had, &will) {
		resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("code_sha256"), had.SHA256)...)
	}
}

func newCode(had, will *functionModel) bool {
	return !will.Files.Equal(had.Files) || !will.Runtime.Equal(had.Runtime) || !will.Name.Equal(had.Name)
}

func (r *functionResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var m functionModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	v, err := r.Client.Functions.Create(ctx, m.input())
	if v != nil {
		m.deployed(v)
		resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
	}
	switch {
	case err != nil && v == nil && datadack.IsConflict(err):
		resp.Diagnostics.AddError("The function exists already", err.Error()+"\n\nTo manage it here, import it with its name. Its code is then replaced by the files of the configuration.")
	case err != nil:
		fw.AddError(&resp.Diagnostics, "create the function", err)
	}
}

func (r *functionResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var m functionModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	v, err := r.Client.Functions.Get(ctx, m.ID.ValueString())
	if datadack.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		fw.AddError(&resp.Diagnostics, "read the function", err)
		return
	}
	if v.PackageType != "zip" {
		resp.Diagnostics.AddError("This function is not made of files", "The function "+v.Name+" is made of a "+v.PackageType+" package, which this resource cannot manage.")
		return
	}
	m.from(v)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *functionResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var m, had functionModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &had)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var v *datadack.Function
	var err error
	if in := m.input(); newCode(&had, &m) {
		v, err = r.Client.Functions.Deploy(ctx, in)
	} else {
		v, err = r.Client.Functions.Configure(ctx, in.Name, in.FunctionConfig)
	}
	if v != nil {
		m.deployed(v)
		resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
	}
	if err != nil {
		fw.AddError(&resp.Diagnostics, "update the function", err)
	}
}

func (r *functionResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var m functionModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.Client.Functions.Delete(ctx, m.ID.ValueString()); err != nil {
		fw.AddError(&resp.Diagnostics, "delete the function", err)
	}
}

func (*functionResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
