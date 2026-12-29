package framework

import (
	"context"

	datadack "github.com/DataDack/datadack-go"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// BillingCycle is the billing_cycle attribute. It has no default, because one
// would move an imported hourly resource to monthly and charge a month.
func BillingCycle(more string) schema.StringAttribute {
	return schema.StringAttribute{
		MarkdownDescription: "`monthly` or `hourly`. A new resource is billed monthly when this is left out. Not every account may use hourly billing. " + more,
		Optional:            true, Computed: true,
		PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
		Validators:    []validator.String{stringvalidator.OneOf(datadack.BillingMonthly, datadack.BillingHourly)},
	}
}

// NewBilling is the billing of a new resource.
func NewBilling(cycle types.String) string {
	if cycle.ValueString() == "" {
		return datadack.BillingMonthly
	}
	return cycle.ValueString()
}

// ReadBilling puts a resource's real billing into the state. A key that may
// not read the billing leaves what the state had.
func ReadBilling(ctx context.Context, c *datadack.Client, id string, cycle *types.String) {
	if now, err := c.BillingCycle(ctx, id); err == nil && now != "" {
		*cycle = types.StringValue(now)
	}
	if cycle.IsUnknown() {
		*cycle = types.StringNull()
	}
}

// SetsBilling reports whether the plan asks for another billing than the state
// has. Leaving the attribute out asks for nothing.
func SetsBilling(plan, state types.String) bool {
	return !plan.IsNull() && !plan.IsUnknown() && !plan.Equal(state)
}

// KeepBilling refuses another billing for a resource that the API cannot move
// by itself.
func KeepBilling(diags *diag.Diagnostics, plan, state types.String, what string) {
	if !state.IsNull() && SetsBilling(plan, state) {
		diags.AddAttributeError(path.Root("billing_cycle"), "The billing cannot be changed here",
			"This "+what+" is billed "+state.ValueString()+". DataDack sets that when it is created, and afterwards it follows the VM it is attached to. Change billing_cycle on the VM, and leave it out here.")
	}
}
