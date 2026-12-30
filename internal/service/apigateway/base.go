// Package apigateway holds HTTP APIs: their integrations, routes, authorizers,
// stages and deployments, and the keys and usage plans of their callers.
package apigateway

import (
	"context"
	"time"

	datadack "github.com/DataDack/datadack-go"
	"github.com/hashicorp/terraform-plugin-framework-validators/float64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	fw "github.com/DataDack/terraform-provider-datadack/internal/framework"
)

// kind is a resource whose state is M. Its functions call the API and write
// what they learn into the state.
type kind[M any] struct {
	fw.WithClient
	name      string // after "datadack_"
	what      string // in messages
	updatable []string
	schema    schema.Schema
	importAs  []string // the parts of an import id
	// create says whether the thing exists, also when it returns an error.
	create func(context.Context, *datadack.Client, *M) (bool, error)
	read   func(context.Context, *datadack.Client, *M) error
	update func(context.Context, *datadack.Client, *M) error // nil when every field replaces
	remove func(context.Context, *datadack.Client, *M) error
}

func (k *kind[M]) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_" + k.name
}

func (k *kind[M]) Updatable() []string { return k.updatable }

func (k *kind[M]) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = k.schema
}

func (k *kind[M]) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var m M
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	made, err := k.create(ctx, k.Client, &m)
	if made {
		resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
	}
	if err != nil {
		fw.AddError(&resp.Diagnostics, "create the "+k.what, err)
	}
}

func (k *kind[M]) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var m M
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	switch err := k.read(ctx, k.Client, &m); {
	case datadack.IsNotFound(err):
		resp.State.RemoveResource(ctx)
	case err != nil:
		fw.AddError(&resp.Diagnostics, "read the "+k.what, err)
	default:
		resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
	}
}

func (k *kind[M]) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var m M
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() || k.update == nil {
		return
	}
	if err := k.update(ctx, k.Client, &m); err != nil {
		fw.AddError(&resp.Diagnostics, "update the "+k.what, err)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

// patience is how long a delete waits for others to let go. Terraform may
// delete something while it still updates what used it.
var patience, pause = 30 * time.Second, 2 * time.Second

func (k *kind[M]) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var m M
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	err := k.remove(ctx, k.Client, &m)
	for end := time.Now().Add(patience); datadack.IsConflict(err) && time.Now().Before(end); err = k.remove(ctx, k.Client, &m) {
		select {
		case <-ctx.Done():
			err = ctx.Err()
		case <-time.After(pause):
			continue
		}
		break
	}
	if err != nil {
		fw.AddError(&resp.Diagnostics, "delete the "+k.what, err)
	}
}

func (k *kind[M]) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	fw.ImportParts(ctx, req, resp, k.importAs...)
}

func name(what string) schema.StringAttribute {
	return schema.StringAttribute{MarkdownDescription: "The " + what + "'s name, up to 128 characters.", Required: true, Validators: []validator.String{stringvalidator.LengthBetween(1, 128)}}
}

func description(what string) schema.StringAttribute {
	return schema.StringAttribute{MarkdownDescription: "What the " + what + " is for, up to 1024 characters.", Optional: true, Validators: []validator.String{stringvalidator.LengthBetween(1, 1024)}}
}

func apiID() schema.StringAttribute { return fw.Fixed("The id of the `datadack_api`.") }

// limits are the fields of a limit on requests.
type limits struct {
	Rate  types.Float64 `tfsdk:"rate"`
	Burst types.Int64   `tfsdk:"burst"`
}

func limitFields() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		"rate":  schema.Float64Attribute{MarkdownDescription: "How many requests a second.", Required: true, Validators: []validator.Float64{float64validator.AtLeast(0.01)}},
		"burst": schema.Int64Attribute{MarkdownDescription: "How many requests at once.", Required: true, Validators: []validator.Int64{int64validator.AtLeast(1)}},
	}
}

func limitsOf(rate float64, burst int) *limits {
	if rate == 0 && burst == 0 {
		return nil
	}
	return &limits{types.Float64Value(rate), types.Int64Value(int64(burst))}
}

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
