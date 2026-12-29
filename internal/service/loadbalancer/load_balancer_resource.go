// Package loadbalancer holds load balancers, their listeners and target groups.
package loadbalancer

import (
	"context"

	datadack "github.com/DataDack/datadack-go"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	fw "github.com/DataDack/terraform-provider-datadack/internal/framework"
)

type balancerResource struct{ fw.WithClient }

// NewLoadBalancer is the datadack_load_balancer resource.
func NewLoadBalancer() resource.Resource { return &balancerResource{} }

var (
	_ fw.Resource                         = (*balancerResource)(nil)
	_ resource.ResourceWithValidateConfig = (*balancerResource)(nil)
)

// balancerFields are the fields that the resource and the data source share.
type balancerFields struct {
	ID               types.String `tfsdk:"id"`
	Name             types.String `tfsdk:"name"`
	Type             types.String `tfsdk:"type"`
	SubnetID         types.String `tfsdk:"subnet_id"`
	ExtraSubnetIDs   types.Set    `tfsdk:"extra_subnet_ids"`
	SecurityGroupIDs types.Set    `tfsdk:"security_group_ids"`
	ResourceGroupID  types.String `tfsdk:"resource_group_id"`
	VPCID            types.String `tfsdk:"vpc_id"`
	DNSName          types.String `tfsdk:"dns_name"`
	PublicIP         types.String `tfsdk:"public_ip"`
	PrivateIP        types.String `tfsdk:"private_ip"`
}

type balancerModel struct {
	balancerFields
	BillingCycle types.String   `tfsdk:"billing_cycle"`
	Timeouts     timeouts.Value `tfsdk:"timeouts"`
}

// from fills in what DataDack says about a load balancer.
func (m *balancerFields) from(ctx context.Context, c *datadack.Client, l *datadack.LoadBalancer) error {
	subnets, err := c.LoadBalancers.Subnets(ctx, l.ID)
	if err != nil {
		return err
	}
	groups, err := c.LoadBalancers.SecurityGroups(ctx, l.ID)
	if err != nil {
		return err
	}
	var extra []string
	for _, id := range subnets {
		if id != l.SubnetID {
			extra = append(extra, id)
		}
	}
	m.ID = types.StringValue(l.ID)
	m.Name = types.StringValue(l.Name)
	m.Type = types.StringValue(l.Type)
	m.SubnetID = types.StringValue(l.SubnetID)
	m.ExtraSubnetIDs = fw.SetOf(extra)
	m.SecurityGroupIDs = fw.SetOf(groups)
	m.ResourceGroupID = fw.OptionalString(l.ResourceGroupID)
	m.VPCID = types.StringValue(l.VPCID)
	m.DNSName = types.StringValue(l.DNSName)
	m.PublicIP = types.StringValue(l.PublicIP)
	m.PrivateIP = types.StringValue(l.PrivateIP)
	return nil
}

func (*balancerResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_load_balancer"
}

func (*balancerResource) Updatable() []string {
	return []string{"name", "extra_subnet_ids", "security_group_ids", "timeouts"}
}

func (*balancerResource) Schema(ctx context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "A load balancer that takes traffic from the internet at one address and spreads it over VMs. " +
			"Each port it answers on is a `datadack_load_balancer_listener`, which sends the traffic to a `datadack_target_group`.\n\n" +
			"~> Nobody reaches a load balancer that has no security group. Give it one whose rules let the listeners' ports in.",
		Attributes: map[string]schema.Attribute{
			"id":                 fw.ID(),
			"name":               fw.RequiredName("load balancer"),
			"type":               fw.Fixed("`application` for HTTP and HTTPS listeners, `network` for TCP and TLS listeners.", stringvalidator.OneOf(datadack.LoadBalancerApplication, datadack.LoadBalancerNetwork)),
			"subnet_id":          fw.Fixed("The subnet from which the load balancer reaches its targets. It reaches the other subnets of the same VPC too."),
			"extra_subnet_ids":   fw.OptionalSet("More subnets to be in, to reach targets in other VPCs."),
			"security_group_ids": fw.OptionalSet("The security groups that say who may reach the listeners. Nobody may when this is left out."),
			"billing_cycle": fw.OptionalFixed("`monthly` or `hourly`. A new load balancer is billed monthly, for the month at once, when this is left out. Not every account may use hourly billing.",
				stringvalidator.OneOf(datadack.BillingMonthly, datadack.BillingHourly)),
			"resource_group_id": fw.OptionalFixed("The resource group the load balancer belongs to.", stringvalidator.LengthAtLeast(1)),
			"vpc_id":            fw.Computed("The VPC that `subnet_id` is in."),
			"dns_name":          fw.Computed("The load balancer's own host name. Point your domains here with a CNAME record. It stays when the name changes."),
			"public_ip":         fw.Computed("The load balancer's public address."),
			"private_ip":        fw.Computed("Its address in `subnet_id`."),
			"timeouts":          fw.TimeoutsWithUpdate(ctx),
		},
	}
}

func (*balancerResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var first types.String
	var extra types.Set
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("subnet_id"), &first)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("extra_subnet_ids"), &extra)...)
	if first.IsUnknown() || first.IsNull() {
		return
	}
	for _, id := range fw.Strings(extra) {
		if id == first.ValueString() {
			resp.Diagnostics.AddAttributeError(path.Root("extra_subnet_ids"), "The subnet is named twice", "extra_subnet_ids are the subnets besides subnet_id.")
		}
	}
}

func (r *balancerResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var m balancerModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := fw.Limit(ctx, &resp.Diagnostics, fw.CreateTimeout, m.Timeouts.Create)
	defer cancel()
	fail := func(err error) { fw.AddError(&resp.Diagnostics, "create the load balancer", err) }
	cycle := fw.NewBilling(m.BillingCycle)
	l, err := r.Client.LoadBalancers.Create(ctx, datadack.LoadBalancerCreate{Name: m.Name.ValueString(), Type: m.Type.ValueString(),
		SubnetIDs: append([]string{m.SubnetID.ValueString()}, fw.Strings(m.ExtraSubnetIDs)...), SecurityGroupIDs: fw.Strings(m.SecurityGroupIDs),
		BillingCycle: cycle, ResourceGroupID: m.ResourceGroupID.ValueString()})
	if err != nil {
		fail(err)
		return
	}
	m.BillingCycle = types.StringValue(cycle)
	// It exists from here on, so it goes into the state whatever happens next.
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), l.ID)...)
	if l, err = r.Client.LoadBalancers.WaitActive(ctx, l.ID); err == nil {
		err = m.from(ctx, r.Client, l)
	}
	if err != nil {
		fail(err)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *balancerResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var m balancerModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	l, err := r.Client.LoadBalancers.Get(ctx, m.ID.ValueString())
	if err == nil {
		err = m.from(ctx, r.Client, l)
	}
	if datadack.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		fw.AddError(&resp.Diagnostics, "read the load balancer", err)
		return
	}
	fw.ReadBilling(ctx, r.Client, l.ID, &m.BillingCycle)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *balancerResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var m, old balancerModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &old)...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := fw.Limit(ctx, &resp.Diagnostics, fw.UpdateTimeout, m.Timeouts.Update)
	defer cancel()
	id, api := old.ID.ValueString(), r.Client.LoadBalancers
	var err error
	if fw.Changed(m.Name, old.Name) {
		_, err = api.Update(ctx, id, datadack.LoadBalancerUpdate{Name: m.Name.ValueString()})
	}
	if err == nil && fw.Changed(m.SecurityGroupIDs, old.SecurityGroupIDs) {
		err = api.SetSecurityGroups(ctx, id, fw.Strings(m.SecurityGroupIDs))
	}
	if err == nil && fw.Changed(m.ExtraSubnetIDs, old.ExtraSubnetIDs) {
		err = api.SetSubnets(ctx, id, append([]string{m.SubnetID.ValueString()}, fw.Strings(m.ExtraSubnetIDs)...))
	}
	var l *datadack.LoadBalancer
	if err == nil {
		l, err = api.Get(ctx, id)
	}
	if err == nil {
		err = m.from(ctx, r.Client, l)
	}
	if err != nil {
		fw.AddError(&resp.Diagnostics, "update the load balancer", err)
		return
	}
	if m.BillingCycle.IsUnknown() {
		fw.ReadBilling(ctx, r.Client, id, &m.BillingCycle)
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *balancerResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var m balancerModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := fw.Limit(ctx, &resp.Diagnostics, fw.DeleteTimeout, m.Timeouts.Delete)
	defer cancel()
	id := m.ID.ValueString()
	if !fw.Empty(ctx, &resp.Diagnostics, "load balancer", id, r.contents) {
		return
	}
	err := r.Client.LoadBalancers.Delete(ctx, id)
	if err == nil {
		err = r.Client.LoadBalancers.WaitGone(ctx, id)
	}
	if err != nil {
		fw.AddError(&resp.Diagnostics, "delete the load balancer", err)
	}
}

// contents are the listeners. Terraform deletes its own ones first.
func (r *balancerResource) contents(ctx context.Context, id string) ([]datadack.Content, error) {
	rows, err := r.Client.LoadBalancers.Listeners(ctx, id)
	var out []datadack.Content
	for _, l := range rows {
		out = append(out, datadack.Content{Kind: "listener", ID: l.ID, Name: listenerName(l)})
	}
	return out, err
}

func (*balancerResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
