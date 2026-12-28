package vpc

import (
	"context"

	datadack "github.com/DataDack/datadack-go"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	fw "github.com/DataDack/terraform-provider-datadack/internal/framework"
)

type subnetResource struct{ fw.WithClient }

// NewSubnet is the datadack_subnet resource.
func NewSubnet() resource.Resource { return &subnetResource{} }

var _ fw.Resource = (*subnetResource)(nil)

type subnetModel struct {
	ID               types.String   `tfsdk:"id"`
	Name             types.String   `tfsdk:"name"`
	VPCID            types.String   `tfsdk:"vpc_id"`
	CIDR             types.String   `tfsdk:"cidr"`
	AvailabilityZone types.String   `tfsdk:"availability_zone"`
	IsPublic         types.Bool     `tfsdk:"is_public"`
	Region           types.String   `tfsdk:"region"`
	GatewayIP        types.String   `tfsdk:"gateway_ip"`
	Timeouts         timeouts.Value `tfsdk:"timeouts"`
}

func (m *subnetModel) from(ctx context.Context, c *datadack.Client, v *datadack.Subnet) error {
	zone, err := c.Zones.ByID(ctx, v.AvailabilityZoneID)
	if err != nil {
		return err
	}
	m.ID = types.StringValue(v.ID)
	m.Name = types.StringValue(v.Name)
	m.VPCID = types.StringValue(v.VPCID)
	m.CIDR = types.StringValue(v.CIDR)
	m.AvailabilityZone = types.StringValue(zone.Code)
	m.IsPublic = types.BoolValue(v.IsPublic)
	m.Region = types.StringValue(v.Region)
	m.GatewayIP = fw.OptionalString(v.GatewayIP)
	return nil
}

func (*subnetResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_subnet"
}

func (*subnetResource) Updatable() []string { return []string{"name", "timeouts"} }

func (*subnetResource) Schema(ctx context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "A part of a VPC's address range, in one availability zone.",
		Attributes: map[string]schema.Attribute{
			"id":                fw.ID(),
			"name":              fw.Name("subnet"),
			"vpc_id":            fw.Fixed("The VPC the subnet is in."),
			"cidr":              fw.Fixed("The subnet's IPv4 range. It must be inside the VPC's and not overlap another subnet.", fw.IPv4CIDR()),
			"availability_zone": fw.Fixed("The zone's code, such as `ap-south-3a`."),
			"is_public": schema.BoolAttribute{
				MarkdownDescription: "Whether the subnet is public. Private by default. Changing it replaces the resource.",
				Optional:            true, Computed: true,
				Default:       booldefault.StaticBool(false),
				PlanModifiers: []planmodifier.Bool{boolplanmodifier.RequiresReplace()},
			},
			"region":     fw.Computed("The region's code. It is the VPC's."),
			"gateway_ip": fw.Computed("The address of the subnet's gateway."),
			"timeouts":   fw.Timeouts(ctx),
		},
	}
}

func (r *subnetResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var m subnetModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := fw.Limit(ctx, &resp.Diagnostics, fw.CreateTimeout, m.Timeouts.Create)
	defer cancel()
	fail := func(err error) { fw.AddError(&resp.Diagnostics, "create the subnet", err) }
	zone, err := r.Client.Zones.ByCode(ctx, m.AvailabilityZone.ValueString())
	if err != nil {
		resp.Diagnostics.AddAttributeError(path.Root("availability_zone"), "Unknown availability zone", err.Error())
		return
	}
	v, err := r.Client.Subnets.Create(ctx, datadack.SubnetCreate{
		Name: m.Name.ValueString(), VPCID: m.VPCID.ValueString(), CIDR: m.CIDR.ValueString(),
		Region: zone.RegionCode, AvailabilityZoneID: zone.ID, IsPublic: m.IsPublic.ValueBool(),
	})
	if err != nil {
		fail(err)
		return
	}
	// From here on the subnet exists, so it goes into the state whatever
	// happens next.
	save := func(v *datadack.Subnet) {
		if err := m.from(ctx, r.Client, v); err != nil {
			fail(err)
			return
		}
		resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
	}
	save(v)
	if v, err = r.Client.Subnets.WaitAvailable(ctx, v.ID); err != nil {
		fail(err)
		return
	}
	save(v)
}

func (r *subnetResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var m subnetModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	v, err := r.Client.Subnets.Get(ctx, m.ID.ValueString())
	if datadack.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err == nil {
		err = m.from(ctx, r.Client, v)
	}
	if err != nil {
		fw.AddError(&resp.Diagnostics, "read the subnet", err)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *subnetResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var m subnetModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	v, err := r.Client.Subnets.Update(ctx, m.ID.ValueString(), datadack.SubnetUpdate{Name: m.Name.ValueString()})
	if err == nil {
		err = m.from(ctx, r.Client, v)
	}
	if err != nil {
		fw.AddError(&resp.Diagnostics, "update the subnet", err)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *subnetResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var m subnetModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := fw.Limit(ctx, &resp.Diagnostics, fw.DeleteTimeout, m.Timeouts.Delete)
	defer cancel()
	id := m.ID.ValueString()
	if !fw.Empty(ctx, &resp.Diagnostics, "subnet", id, r.Client.Subnets.Contents) {
		return
	}
	err := r.Client.Subnets.Delete(ctx, id)
	if err == nil {
		err = r.Client.Subnets.WaitGone(ctx, id)
	}
	if err != nil {
		fw.AddError(&resp.Diagnostics, "delete the subnet", err)
	}
}

func (*subnetResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
