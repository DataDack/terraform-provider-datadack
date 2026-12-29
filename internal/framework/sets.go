package framework

import (
	"context"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// Strings are the texts of a set or list.
func Strings(v interface{ Elements() []attr.Value }) []string {
	var out []string
	for _, e := range v.Elements() {
		if s, ok := e.(types.String); ok {
			out = append(out, s.ValueString())
		}
	}
	return out
}

func values(rows []string) []attr.Value {
	out := []attr.Value{}
	for _, r := range rows {
		out = append(out, types.StringValue(r))
	}
	return out
}

// SetOf is null when there is nothing in it.
func SetOf(rows []string) types.Set {
	if len(rows) == 0 {
		return types.SetNull(types.StringType)
	}
	return types.SetValueMust(types.StringType, values(rows))
}

// ListOf is null when there is nothing in it.
func ListOf(rows []string) types.List {
	if len(rows) == 0 {
		return types.ListNull(types.StringType)
	}
	return types.ListValueMust(types.StringType, values(rows))
}

// OptionalSet is a set of ids that may be left out, but not be empty.
func OptionalSet(description string, rules ...validator.Set) schema.SetAttribute {
	return schema.SetAttribute{MarkdownDescription: description, ElementType: types.StringType, Optional: true,
		Validators: append([]validator.Set{setvalidator.SizeAtLeast(1)}, rules...)}
}

// OptionalInt is null for 0.
func OptionalInt(n int) types.Int64 {
	if n == 0 {
		return types.Int64Null()
	}
	return types.Int64Value(int64(n))
}

// Int is a pointer to a number, nil when it is null.
func Int(v types.Int64) *int {
	if v.IsNull() || v.IsUnknown() {
		return nil
	}
	n := int(v.ValueInt64())
	return &n
}

// FixedInt is a required number that cannot change.
func FixedInt(description string, rules ...validator.Int64) schema.Int64Attribute {
	return schema.Int64Attribute{MarkdownDescription: description + " Changing it replaces the resource.", Required: true,
		PlanModifiers: []planmodifier.Int64{int64planmodifier.RequiresReplace()}, Validators: rules}
}

// Replaced is an optional text field that cannot change and that DataDack does
// not fill in.
func Replaced(description string, rules ...validator.String) schema.StringAttribute {
	return schema.StringAttribute{MarkdownDescription: description + " Changing it replaces the resource.", Optional: true,
		PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()}, Validators: rules}
}

// ImportParts imports what is found by several ids, written with slashes
// between them.
func ImportParts(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse, fields ...string) {
	parts := strings.Split(req.ID, "/")
	if len(parts) != len(fields) {
		resp.Diagnostics.AddError("Not a valid import id", "Write it as "+strings.Join(fields, "/")+".")
		return
	}
	for i, f := range fields {
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root(f), parts[i])...)
	}
}
