package framework

import (
	"context"
	"fmt"
	"net/netip"
	"slices"
	"time"

	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// Time limits when the configuration sets none.
const (
	CreateTimeout = 20 * time.Minute
	UpdateTimeout = 20 * time.Minute
	DeleteTimeout = 20 * time.Minute
)

// ID is the id field of every resource.
func ID() schema.StringAttribute {
	return Computed("The resource's id.")
}

// Computed is a read-only text field that does not change once it is set.
func Computed(description string) schema.StringAttribute {
	return schema.StringAttribute{
		MarkdownDescription: description,
		Computed:            true,
		PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
	}
}

// Name is the name of a resource that DataDack names itself when left out.
func Name(what string) schema.StringAttribute {
	return schema.StringAttribute{
		MarkdownDescription: "The " + what + "'s name, 2 to 100 characters. DataDack picks one when left out.",
		Optional:            true,
		Computed:            true,
		PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
		Validators:          NameRules(),
	}
}

// NameRules are the limits of every name.
func NameRules() []validator.String {
	return []validator.String{stringvalidator.LengthBetween(2, 100)}
}

// Fixed is a required text field that cannot change: another value replaces the
// resource.
func Fixed(description string, rules ...validator.String) schema.StringAttribute {
	return schema.StringAttribute{
		MarkdownDescription: description + " Changing it replaces the resource.",
		Required:            true,
		PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
		Validators:          rules,
	}
}

// Timeouts is the time limits field of a resource that takes a while.
func Timeouts(ctx context.Context) schema.Attribute {
	return timeouts.Attributes(ctx, timeouts.Opts{
		Create: true, CreateDescription: "How long to wait until it is ready, such as `30m`. 20 minutes by default.",
		Delete: true, DeleteDescription: "How long to wait until it is deleted. 20 minutes by default.",
	})
}

// TimeoutsWithUpdate is Timeouts for a resource whose changes take a while too.
func TimeoutsWithUpdate(ctx context.Context) schema.Attribute {
	return timeouts.Attributes(ctx, timeouts.Opts{
		Create: true, CreateDescription: "How long to wait until it is ready, such as `30m`. 20 minutes by default.",
		Update: true, UpdateDescription: "How long a change may take. 20 minutes by default.",
		Delete: true, DeleteDescription: "How long to wait until it is deleted. 20 minutes by default.",
	})
}

// Description is a text that DataDack can replace but not empty.
func Description(what string) schema.StringAttribute {
	return schema.StringAttribute{
		MarkdownDescription: "What the " + what + " is for. DataDack can replace a description but not empty it, so removing this line keeps the last one.",
		Optional:            true, Computed: true,
		PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
		Validators:    []validator.String{stringvalidator.LengthBetween(1, 500)},
	}
}

// RequiredName is the name of a resource that DataDack does not name itself.
func RequiredName(what string) schema.StringAttribute {
	return schema.StringAttribute{MarkdownDescription: "The " + what + "'s name, 2 to 100 characters.", Required: true, Validators: NameRules()}
}

// OptionalFixed is an optional text field that cannot change. DataDack fills it
// in when it is left out.
func OptionalFixed(description string, rules ...validator.String) schema.StringAttribute {
	return schema.StringAttribute{
		MarkdownDescription: description + " Changing it replaces the resource.",
		Optional:            true, Computed: true,
		PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplaceIfConfigured(), stringplanmodifier.UseStateForUnknown()},
		Validators:    rules,
	}
}

// Replaces reports whether a planned change replaces the resource, for use in
// ModifyPlan. The framework itself does not say so there. Every field that is
// neither updatable nor read-only replaces the resource, which
// TestEveryFieldIsClassified makes sure of.
func Replaces(ctx context.Context, r Resource, req resource.ModifyPlanRequest) bool {
	if req.State.Raw.IsNull() || req.Plan.Raw.IsNull() {
		return false
	}
	var plan, state map[string]tftypes.Value
	if req.Plan.Raw.As(&plan) != nil || req.State.Raw.As(&state) != nil {
		return false
	}
	for name, a := range req.Plan.Schema.GetAttributes() {
		readOnly := a.IsComputed() && !a.IsOptional()
		if !readOnly && !slices.Contains(r.Updatable(), name) && !plan[name].Equal(state[name]) {
			return true
		}
	}
	return false
}

// Limit is the context for one operation. It ends after the configured time.
func Limit(ctx context.Context, diags *diag.Diagnostics, byDefault time.Duration, read func(context.Context, time.Duration) (time.Duration, diag.Diagnostics)) (context.Context, context.CancelFunc) {
	d, more := read(ctx, byDefault)
	diags.Append(more...)
	if d <= 0 {
		d = byDefault
	}
	return context.WithTimeout(ctx, d)
}

type cidr struct{ v4 bool }

// CIDR accepts a network such as 10.0.0.0/16, written the way the API returns
// it. Otherwise every plan would show a difference.
func CIDR() validator.String { return cidr{} }

// IPv4CIDR accepts only an IPv4 network.
func IPv4CIDR() validator.String { return cidr{v4: true} }

func (cidr) Description(context.Context) string { return "a network such as 10.0.0.0/16" }

func (c cidr) MarkdownDescription(ctx context.Context) string { return c.Description(ctx) }

func (c cidr) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	v := req.ConfigValue.ValueString()
	p, err := netip.ParsePrefix(v)
	switch {
	case err != nil:
		resp.Diagnostics.AddAttributeError(req.Path, "Not a network", fmt.Sprintf("%q is not a network such as 10.0.0.0/16. A single address ends in /32.", v))
	case c.v4 && !p.Addr().Is4():
		resp.Diagnostics.AddAttributeError(req.Path, "Not an IPv4 network", fmt.Sprintf("%q is not an IPv4 network such as 10.0.0.0/16.", v))
	case p.Masked().String() != v:
		resp.Diagnostics.AddAttributeError(req.Path, "Not a network's first address", fmt.Sprintf("Write %q as %q.", v, p.Masked()))
	}
}

type address struct{}

// IPv4Address accepts a single IPv4 address, without a length.
func IPv4Address() validator.String { return address{} }

func (address) Description(context.Context) string { return "an IPv4 address such as 10.0.1.20" }

func (a address) MarkdownDescription(ctx context.Context) string { return a.Description(ctx) }

func (address) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	if a, err := netip.ParseAddr(req.ConfigValue.ValueString()); err != nil || !a.Is4() {
		resp.Diagnostics.AddAttributeError(req.Path, "Not an IPv4 address", fmt.Sprintf("%q is not an address such as 10.0.1.20.", req.ConfigValue.ValueString()))
	}
}
