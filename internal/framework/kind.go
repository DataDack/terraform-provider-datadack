package framework

import (
	"context"
	"errors"
	"time"

	datadack "github.com/DataDack/datadack-go"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
)

// Warning is what a person should know about something that was made.
type Warning struct{ Title, Detail string }

func (w Warning) Error() string { return w.Title + ": " + w.Detail }

// Kind is a resource whose state is M. Its functions call the API and write what
// they learn into the state. A create may answer with a Warning.
type Kind[M any] struct {
	WithClient
	TypeName string   // after "datadack_"
	What     string   // in messages
	Fields   []string // those that change in place
	Attrs    schema.Schema
	ImportAs []string // the parts of an import id
	// Make says whether the thing exists, also when it returns an error.
	Make   func(context.Context, *datadack.Client, *M) (bool, error)
	Look   func(context.Context, *datadack.Client, *M) error
	Change func(context.Context, *datadack.Client, *M) error // nil when every field replaces
	Drop   func(context.Context, *datadack.Client, *M) error
}

func (k *Kind[M]) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_" + k.TypeName
}

func (k *Kind[M]) Updatable() []string { return k.Fields }

func (k *Kind[M]) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = k.Attrs
}

func (k *Kind[M]) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var m M
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	made, err := k.Make(ctx, k.Client, &m)
	if made {
		resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
	}
	var w Warning
	switch {
	case made && errors.As(err, &w):
		resp.Diagnostics.AddWarning(w.Title, w.Detail)
	case err != nil:
		AddError(&resp.Diagnostics, "create the "+k.What, err)
	}
}

func (k *Kind[M]) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var m M
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	switch err := k.Look(ctx, k.Client, &m); {
	case datadack.IsNotFound(err):
		resp.State.RemoveResource(ctx)
	case err != nil:
		AddError(&resp.Diagnostics, "read the "+k.What, err)
	default:
		resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
	}
}

func (k *Kind[M]) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var m M
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() || k.Change == nil {
		return
	}
	if err := k.Change(ctx, k.Client, &m); err != nil {
		AddError(&resp.Diagnostics, "update the "+k.What, err)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

// patience is how long a delete waits for others to let go. Terraform may
// delete something while it still updates what used it.
var patience, pause = 30 * time.Second, 2 * time.Second

func (k *Kind[M]) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var m M
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	err := k.Drop(ctx, k.Client, &m)
	for end := time.Now().Add(patience); datadack.IsConflict(err) && time.Now().Before(end); err = k.Drop(ctx, k.Client, &m) {
		select {
		case <-ctx.Done():
			err = ctx.Err()
		case <-time.After(pause):
			continue
		}
		break
	}
	if err != nil {
		AddError(&resp.Diagnostics, "delete the "+k.What, err)
	}
}

func (k *Kind[M]) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	ImportParts(ctx, req, resp, k.ImportAs...)
}
