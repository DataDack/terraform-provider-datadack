package framework

import (
	"fmt"
	"strings"

	datadack "github.com/DataDack/datadack-go"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

// LookupID and LookupName are the two ways to find something: exactly one is
// set.
func LookupID(what string) schema.StringAttribute {
	return schema.StringAttribute{
		MarkdownDescription: "The id of the " + what + ". Give this or `name`.",
		Optional:            true, Computed: true,
		Validators: []validator.String{stringvalidator.ExactlyOneOf(path.MatchRoot("id"), path.MatchRoot("name"))},
	}
}

// LookupName goes with LookupID.
func LookupName(what string) schema.StringAttribute {
	return schema.StringAttribute{
		MarkdownDescription: "The exact name of the " + what + ". Give this or `id`.",
		Optional:            true, Computed: true,
	}
}

// Found is a read-only text field of a data source.
func Found(description string) schema.StringAttribute {
	return schema.StringAttribute{MarkdownDescription: description, Computed: true}
}

// One picks the row with a name. None and several are both errors, because
// guessing would point other resources at the wrong thing.
func One[T any](rows []T, what, name string, read func(T) (name, id string)) (*T, error) {
	var hits []T
	var ids []string
	for _, r := range rows {
		if n, id := read(r); n == name {
			hits, ids = append(hits, r), append(ids, id)
		}
	}
	switch len(hits) {
	case 0:
		return nil, fmt.Errorf("there is no %s named %q in this account", what, name)
	case 1:
		return &hits[0], nil
	}
	return nil, fmt.Errorf("%d %ss are named %q; look it up by id instead: %s", len(hits), what, name, strings.Join(ids, ", "))
}

// List writes contents one per line.
func List(rows []datadack.Content) string {
	var b strings.Builder
	for _, r := range rows {
		b.WriteString("\n  - " + r.String())
	}
	return b.String()
}
