// Package framework holds what every resource and data source shares.
package framework

import (
	"context"
	"errors"
	"fmt"

	datadack "github.com/DataDack/datadack-go"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// Resource is a resource of this provider.
type Resource interface {
	resource.ResourceWithConfigure
	resource.ResourceWithImportState
	// Updatable names the fields that change without replacing the resource.
	// Every other field must replace it or be read-only; a test checks this.
	Updatable() []string
}

// WithClient is embedded in every resource.
type WithClient struct{ Client *datadack.Client }

// Configure takes the client the provider made.
func (w *WithClient) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	w.Client = client(req.ProviderData, &resp.Diagnostics)
}

// DataWithClient is embedded in every data source.
type DataWithClient struct{ Client *datadack.Client }

// Configure takes the client the provider made.
func (w *DataWithClient) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	w.Client = client(req.ProviderData, &resp.Diagnostics)
}

func client(data any, diags *diag.Diagnostics) *datadack.Client {
	if data == nil {
		return nil // Terraform asks before the provider is configured
	}
	c, ok := data.(*datadack.Client)
	if !ok {
		diags.AddError("Bug in the DataDack provider", fmt.Sprintf("The provider passed a %T instead of its client. Please report this.", data))
	}
	return c
}

// AddError reports a failed call. action completes "Could not …", such as
// "create the VPC".
func AddError(diags *diag.Diagnostics, action string, err error) {
	detail := err.Error()
	if datadack.IsUnsure(err) {
		detail += "\n\nThe connection failed before DataDack answered, so the change may have been made all the same. " +
			"Check in the console before you apply again. A resource that was created can be brought in with terraform import."
	}
	var se *datadack.StateError
	if errors.As(err, &se) && se.Status == datadack.StatusFailed {
		detail += "\n\nDataDack accepted the request but could not finish it. The next apply deletes this one and tries again."
	}
	diags.AddError("Could not "+action, detail)
}

// Empty reports whether something can be deleted without taking anything else
// with it, and explains when it cannot.
func Empty(ctx context.Context, diags *diag.Diagnostics, what, id string, contents func(context.Context, string) ([]datadack.Content, error)) bool {
	rows, err := contents(ctx, id)
	if datadack.IsNotFound(err) {
		return true
	}
	if err != nil {
		AddError(diags, "check what the "+what+" still holds", err)
		return false
	}
	if len(rows) > 0 {
		diags.AddError("The "+what+" is not empty",
			"DataDack would delete these together with the "+what+", or refuse because of them:\n"+List(rows)+
				"\n\nTerraform did not make them for this "+what+", or does not know that they belong to it. "+
				"Delete them first, or bring them in with terraform import.")
	}
	return len(rows) == 0
}

// OptionalString is null for "".
func OptionalString(s string) types.String {
	if s == "" {
		return types.StringNull()
	}
	return types.StringValue(s)
}

// Changed reports whether a planned value is known and differs from the state.
func Changed(plan, state interface {
	IsUnknown() bool
	String() string
}) bool {
	return !plan.IsUnknown() && plan.String() != state.String()
}
