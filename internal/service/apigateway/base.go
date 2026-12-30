// Package apigateway holds HTTP APIs: their integrations, routes, authorizers,
// stages and deployments, and the keys and usage plans of their callers.
package apigateway

import (
	"github.com/hashicorp/terraform-plugin-framework-validators/float64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	fw "github.com/DataDack/terraform-provider-datadack/internal/framework"
)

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
