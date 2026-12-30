package provider

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"

	fw "github.com/DataDack/terraform-provider-datadack/internal/framework"
)

// Every field must be exactly one of: updatable, replacing the resource, or
// read-only. A field that is none of them would be accepted and then ignored.
func TestEveryFieldIsClassified(t *testing.T) {
	ctx := context.Background()
	for _, make := range (&datadackProvider{}).Resources(ctx) {
		raw := make()
		r, ok := raw.(fw.Resource)
		name := typeName(raw)
		if !ok {
			t.Errorf("%s does not implement framework.Resource", name)
			continue
		}
		var resp resource.SchemaResponse
		r.Schema(ctx, resource.SchemaRequest{}, &resp)
		if d := resp.Schema.ValidateImplementation(ctx); d.HasError() {
			t.Errorf("%s: %v", name, d)
		}
		for field, a := range resp.Schema.Attributes {
			var is []string
			if slices.Contains(r.Updatable(), field) {
				is = append(is, "updatable")
			}
			if replaces(ctx, a) {
				is = append(is, "replace")
			}
			if a.IsComputed() && !a.IsOptional() {
				is = append(is, "read-only")
			}
			if len(is) != 1 {
				t.Errorf("%s.%s must be one of updatable, replace and read-only; it is %v", name, field, is)
			}
			if a.GetMarkdownDescription() == "" && field != "timeouts" {
				t.Errorf("%s.%s has no description", name, field)
			}
			if slices.Contains(is, "replace") && !strings.Contains(a.GetMarkdownDescription(), "replaces the resource") {
				t.Errorf("%s.%s: the description must say that a change replaces the resource", name, field)
			}
		}
		for _, field := range r.Updatable() {
			if resp.Schema.Attributes[field] == nil {
				t.Errorf("%s: Updatable names %s, which is not a field", name, field)
			}
		}
	}
}

func replaces(ctx context.Context, a schema.Attribute) bool {
	var texts []string
	switch a := a.(type) {
	case schema.StringAttribute:
		for _, m := range a.PlanModifiers {
			texts = append(texts, m.Description(ctx))
		}
	case schema.BoolAttribute:
		for _, m := range a.PlanModifiers {
			texts = append(texts, m.Description(ctx))
		}
	case schema.Int64Attribute:
		for _, m := range a.PlanModifiers {
			texts = append(texts, m.Description(ctx))
		}
	case schema.SetAttribute:
		for _, m := range a.PlanModifiers {
			texts = append(texts, m.Description(ctx))
		}
	case schema.MapAttribute:
		for _, m := range a.PlanModifiers {
			texts = append(texts, m.Description(ctx))
		}
	case schema.Float64Attribute:
		for _, m := range a.PlanModifiers {
			texts = append(texts, m.Description(ctx))
		}
	}
	return strings.Contains(strings.Join(texts, " "), "destroy and recreate")
}

func typeName(r resource.Resource) string {
	var resp resource.MetadataResponse
	r.Metadata(context.Background(), resource.MetadataRequest{ProviderTypeName: "datadack"}, &resp)
	return resp.TypeName
}

// Everything the provider offers has an example, which also goes into its
// documentation page.
func TestEverythingHasAnExample(t *testing.T) {
	ctx := context.Background()
	need := []string{"provider/provider.tf"}
	for _, make := range (&datadackProvider{}).Resources(ctx) {
		name := typeName(make())
		need = append(need, "resources/"+name+"/resource.tf", "resources/"+name+"/import.sh")
	}
	for _, make := range (&datadackProvider{}).DataSources(ctx) {
		var resp datasource.MetadataResponse
		make().Metadata(ctx, datasource.MetadataRequest{ProviderTypeName: "datadack"}, &resp)
		need = append(need, "data-sources/"+resp.TypeName+"/data-source.tf")
	}
	for _, f := range need {
		if _, err := os.Stat(filepath.Join("../../examples", f)); err != nil {
			t.Error(err)
		}
	}
}
