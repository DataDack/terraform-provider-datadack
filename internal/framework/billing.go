package framework

import (
	datadack "github.com/DataDack/datadack-go"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// BillingCycle is the billing_cycle attribute. The API does not say how a
// resource is billed, so it has no default: a guess for an imported resource
// could charge a month.
func BillingCycle(more string) schema.StringAttribute {
	return schema.StringAttribute{
		MarkdownDescription: "`monthly` or `hourly`. A new resource is billed monthly when this is left out. Not every account may use hourly billing. " + more +
			" DataDack does not report the billing, so Terraform does not notice a change made in the console.",
		Optional:   true,
		Validators: []validator.String{stringvalidator.OneOf(datadack.BillingMonthly, datadack.BillingHourly)},
	}
}

// NewBilling is the billing of a new resource.
func NewBilling(cycle types.String) string {
	if cycle.ValueString() == "" {
		return datadack.BillingMonthly
	}
	return cycle.ValueString()
}

// SetsBilling reports whether the plan asks for another billing than the state
// has. Leaving the attribute out asks for nothing.
func SetsBilling(plan, state types.String) bool {
	return !plan.IsNull() && !plan.Equal(state)
}

// KeepBilling refuses another billing for a resource that the API cannot move
// by itself.
func KeepBilling(diags *diag.Diagnostics, plan, state types.String, what string) {
	if SetsBilling(plan, state) {
		diags.AddAttributeError(path.Root("billing_cycle"), "The billing cannot be changed here",
			"DataDack sets the billing of a "+what+" when it is created. Afterwards it follows the VM it is attached to: change billing_cycle there, and remove or restore it here.")
	}
}
