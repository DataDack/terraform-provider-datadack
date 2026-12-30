package apigateway

import (
	"context"
	"regexp"

	datadack "github.com/DataDack/datadack-go"
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/mapvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/mapplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	fw "github.com/DataDack/terraform-provider-datadack/internal/framework"
)

func sources() schema.ListAttribute {
	return schema.ListAttribute{
		MarkdownDescription: "Where a request carries the caller's proof, such as `$request.header.Authorization`, which is the default, or `$request.querystring.token`. A request without it is refused.",
		ElementType:         types.StringType, Optional: true, Computed: true,
		Default: listdefault.StaticValue(types.ListValueMust(types.StringType, []attr.Value{types.StringValue(bearer)})),
		Validators: []validator.List{listvalidator.SizeAtLeast(1),
			listvalidator.ValueStringsAre(stringvalidator.RegexMatches(regexp.MustCompile(`^\$request\.(header|querystring)\.[A-Za-z0-9_-]+$`), "must be like $request.header.Authorization or $request.querystring.token"))},
	}
}

type deploymentModel struct {
	ID          types.String `tfsdk:"id"`
	API         types.String `tfsdk:"api_id"`
	Description types.String `tfsdk:"description"`
	Triggers    types.Map    `tfsdk:"triggers"`
}

// NewDeployment is the datadack_api_deployment resource.
func NewDeployment() resource.Resource {
	return &kind[deploymentModel]{name: "api_deployment", what: "deployment", importAs: []string{"api_id", "id"},
		schema: schema.Schema{
			MarkdownDescription: "An API's routes and integrations as they are at one moment, for a `datadack_api_stage` that must not change with every edit.\n\n" +
				"Put what a new deployment depends on into `triggers`, and set `create_before_destroy`, because the deployment that a stage serves cannot be deleted.",
			Attributes: map[string]schema.Attribute{
				"id":          fw.Computed("The deployment's id."),
				"api_id":      apiID(),
				"description": fw.Replaced("What is in it, up to 1024 characters.", stringvalidator.LengthBetween(1, 1024)),
				"triggers": schema.MapAttribute{MarkdownDescription: "Any texts. Changing them replaces the resource, which deploys again.", Optional: true, ElementType: types.StringType,
					PlanModifiers: []planmodifier.Map{mapplanmodifier.RequiresReplace()}, Validators: []validator.Map{mapvalidator.SizeAtLeast(1)}},
			},
		},
		create: func(ctx context.Context, c *datadack.Client, m *deploymentModel) (bool, error) {
			v, err := c.APIs.CreateDeployment(ctx, m.API.ValueString(), m.Description.ValueString())
			if err != nil {
				return false, err
			}
			m.ID = types.StringValue(v.ID)
			return true, nil
		},
		read: func(ctx context.Context, c *datadack.Client, m *deploymentModel) error {
			v, err := c.APIs.GetDeployment(ctx, m.API.ValueString(), m.ID.ValueString())
			if err == nil {
				m.Description = fw.OptionalString(v.Description)
			}
			return err
		},
		remove: func(ctx context.Context, c *datadack.Client, m *deploymentModel) error {
			return c.APIs.DeleteDeployment(ctx, m.API.ValueString(), m.ID.ValueString())
		},
	}
}

type stageModel struct {
	API         types.String      `tfsdk:"api_id"`
	Name        types.String      `tfsdk:"name"`
	Description types.String      `tfsdk:"description"`
	Deployment  types.String      `tfsdk:"deployment_id"`
	Variables   types.Map         `tfsdk:"variables"`
	Throttle    *limits           `tfsdk:"throttle"`
	Routes      map[string]limits `tfsdk:"route_throttles"`
}

func (m *stageModel) from(v *datadack.APIStage) {
	m.Name, m.Description, m.Deployment = types.StringValue(v.Name), fw.OptionalString(v.Description), fw.OptionalString(v.DeploymentID)
	if v.DeploymentID == "" && !v.AutoDeploy {
		// It serves nothing. The empty text differs from any configuration, so
		// the next apply repairs it.
		m.Deployment = types.StringValue("")
	}
	m.Variables, m.Throttle, m.Routes = texts(v.Variables), limitsOf(v.Throttle.Rate, v.Throttle.Burst), nil
	for key, t := range v.Routes {
		if m.Routes == nil {
			m.Routes = map[string]limits{}
		}
		m.Routes[key] = limits{types.Float64Value(t.Rate), types.Int64Value(int64(t.Burst))}
	}
}

func (m *stageModel) input() datadack.APIStage {
	in := datadack.APIStage{Name: m.Name.ValueString(), Description: m.Description.ValueString(), DeploymentID: m.Deployment.ValueString(),
		AutoDeploy: m.Deployment.ValueString() == "", Variables: textMap(m.Variables), Routes: map[string]datadack.APIThrottle{}}
	if t := m.Throttle; t != nil {
		in.Throttle = datadack.APIThrottle{Rate: t.Rate.ValueFloat64(), Burst: int(t.Burst.ValueInt64())}
	}
	for key, t := range m.Routes {
		in.Routes[key] = datadack.APIThrottle{Rate: t.Rate.ValueFloat64(), Burst: int(t.Burst.ValueInt64())}
	}
	return in
}

// NewStage is the datadack_api_stage resource.
func NewStage() resource.Resource {
	save := func(ctx context.Context, c *datadack.Client, m *stageModel) error {
		v, err := c.APIs.UpdateStage(ctx, m.API.ValueString(), m.input())
		if err == nil {
			m.from(v)
		}
		return err
	}
	return &kind[stageModel]{name: "api_stage", what: "stage", importAs: []string{"api_id", "name"},
		updatable: []string{"description", "deployment_id", "variables", "throttle", "route_throttles"},
		schema: schema.Schema{
			MarkdownDescription: "A version of an API that callers reach, with its own variables and limits. Its name is the first part of the path: the stage `v1` answers at `<endpoint>/v1/…`.\n\n" +
				"An API comes with the stage `$default`, which answers without a name in the path. This resource with the name `$default` takes that stage over, " +
				"and destroying it sets the stage back to how it came, because an API always has it.",
			Attributes: map[string]schema.Attribute{
				"api_id":        apiID(),
				"name":          fw.Fixed("The stage's name: letters, digits, `-` and `_`, or `$default`.", stringvalidator.RegexMatches(regexp.MustCompile(`^([A-Za-z0-9_-]{1,128}|\$default)$`), "must be $default, or up to 128 letters, digits, - and _")),
				"description":   description("stage"),
				"deployment_id": schema.StringAttribute{MarkdownDescription: "The id of the `datadack_api_deployment` to serve. Without it, the stage always serves the routes as they are.", Optional: true, Validators: []validator.String{stringvalidator.LengthAtLeast(1)}},
				"variables":     schema.MapAttribute{MarkdownDescription: "Texts that an integration can use as `${stageVariables.name}`.", Optional: true, ElementType: types.StringType, Validators: []validator.Map{mapvalidator.SizeAtLeast(1)}},
				"throttle":      schema.SingleNestedAttribute{MarkdownDescription: "The limit of each route on its own. More requests are answered with 429.", Optional: true, Attributes: limitFields()},
				"route_throttles": schema.MapNestedAttribute{MarkdownDescription: "Other limits for some routes, by their `route_key`.", Optional: true, Validators: []validator.Map{mapvalidator.SizeAtLeast(1)},
					NestedObject: schema.NestedAttributeObject{Attributes: limitFields()}},
			},
		},
		create: func(ctx context.Context, c *datadack.Client, m *stageModel) (bool, error) {
			if m.Name.ValueString() == datadack.DefaultStage {
				err := save(ctx, c, m)
				return err == nil, err
			}
			v, err := c.APIs.CreateStage(ctx, m.API.ValueString(), m.input())
			if err != nil {
				return false, err
			}
			m.from(v)
			return true, nil
		},
		read: func(ctx context.Context, c *datadack.Client, m *stageModel) error {
			v, err := c.APIs.GetStage(ctx, m.API.ValueString(), m.Name.ValueString())
			if err == nil {
				m.from(v)
			}
			return err
		},
		update: save,
		remove: func(ctx context.Context, c *datadack.Client, m *stageModel) error {
			if m.Name.ValueString() != datadack.DefaultStage {
				return c.APIs.DeleteStage(ctx, m.API.ValueString(), m.Name.ValueString())
			}
			_, err := c.APIs.UpdateStage(ctx, m.API.ValueString(), datadack.APIStage{Name: datadack.DefaultStage, AutoDeploy: true})
			if datadack.IsNotFound(err) {
				return nil
			}
			return err
		},
	}
}

type keyModel struct {
	ID          types.String `tfsdk:"id"`
	Name        types.String `tfsdk:"name"`
	Description types.String `tfsdk:"description"`
	Enabled     types.Bool   `tfsdk:"enabled"`
	Value       types.String `tfsdk:"value"`
}

func (m *keyModel) from(v *datadack.APIKey) {
	m.ID, m.Name, m.Description, m.Enabled = types.StringValue(v.ID), types.StringValue(v.Name), fw.OptionalString(v.Description), types.BoolValue(v.Enabled)
}

func (m *keyModel) input() datadack.APIKeyConfig {
	return datadack.APIKeyConfig{Name: m.Name.ValueString(), Description: m.Description.ValueString(), Enabled: m.Enabled.ValueBool()}
}

// NewKey is the datadack_api_key resource.
func NewKey() resource.Resource {
	return &kind[keyModel]{name: "api_key", what: "API key", importAs: []string{"id"},
		updatable: []string{"name", "description", "enabled"},
		schema: schema.Schema{
			MarkdownDescription: "A key for a caller of your APIs, who sends it in the header `X-Api-Key`. It works for the stages of the `datadack_api_usage_plan`s that it is in, on routes with `api_key_required`.\n\n" +
				"This is not a key to DataDack itself; that is a `datadack_access_key`. The value is in Terraform's state, so keep the state private.",
			Attributes: map[string]schema.Attribute{
				"id":          fw.Computed("The key's id."),
				"name":        name("key"),
				"description": description("key"),
				"enabled":     schema.BoolAttribute{MarkdownDescription: "Whether the key works. `true` by default.", Optional: true, Computed: true, Default: booldefault.StaticBool(true)},
				"value": schema.StringAttribute{MarkdownDescription: "What the caller sends. DataDack chooses it.", Computed: true, Sensitive: true,
					PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()}},
			},
		},
		create: func(ctx context.Context, c *datadack.Client, m *keyModel) (bool, error) {
			v, err := c.APIs.CreateKey(ctx, m.input())
			if err != nil {
				return false, err
			}
			m.from(v)
			m.Value = types.StringValue(v.Value)
			return true, nil
		},
		read: func(ctx context.Context, c *datadack.Client, m *keyModel) error {
			v, err := c.APIs.GetKey(ctx, m.ID.ValueString())
			if err != nil {
				return err
			}
			m.from(v)
			if m.Value.ValueString() != "" {
				return nil
			}
			value, err := c.APIs.KeyValue(ctx, v.ID) // after an import
			m.Value = types.StringValue(value)
			return err
		},
		update: func(ctx context.Context, c *datadack.Client, m *keyModel) error {
			v, err := c.APIs.UpdateKey(ctx, m.ID.ValueString(), m.input())
			if err == nil {
				m.from(v)
			}
			return err
		},
		remove: func(ctx context.Context, c *datadack.Client, m *keyModel) error {
			return c.APIs.DeleteKey(ctx, m.ID.ValueString())
		},
	}
}

type planModel struct {
	ID          types.String `tfsdk:"id"`
	Name        types.String `tfsdk:"name"`
	Description types.String `tfsdk:"description"`
	Throttle    *limits      `tfsdk:"throttle"`
	Quota       *quotaModel  `tfsdk:"quota"`
	Keys        types.Set    `tfsdk:"api_key_ids"`
	Stages      []planStage  `tfsdk:"stages"`
}

type quotaModel struct {
	Limit  types.Int64  `tfsdk:"limit"`
	Period types.String `tfsdk:"period"`
}

type planStage struct {
	API   types.String `tfsdk:"api_id"`
	Stage types.String `tfsdk:"stage"`
}

func (m *planModel) from(v *datadack.UsagePlan) {
	m.ID, m.Name, m.Description = types.StringValue(v.ID), types.StringValue(v.Name), fw.OptionalString(v.Description)
	m.Throttle, m.Quota, m.Keys, m.Stages = nil, nil, fw.SetOf(v.Keys), nil
	if v.Throttle != nil {
		m.Throttle = limitsOf(v.Throttle.Rate, v.Throttle.Burst)
	}
	if v.Quota != nil {
		m.Quota = &quotaModel{types.Int64Value(int64(v.Quota.Limit)), types.StringValue(v.Quota.Period)}
	}
	for _, s := range v.Stages {
		m.Stages = append(m.Stages, planStage{types.StringValue(s.API), types.StringValue(s.Stage)})
	}
}

func (m *planModel) input() datadack.UsagePlan {
	in := datadack.UsagePlan{Name: m.Name.ValueString(), Description: m.Description.ValueString(), Keys: fw.Strings(m.Keys)}
	if t := m.Throttle; t != nil {
		in.Throttle = &datadack.PlanRate{Rate: t.Rate.ValueFloat64(), Burst: int(t.Burst.ValueInt64())}
	}
	if q := m.Quota; q != nil {
		in.Quota = &datadack.PlanQuota{Limit: int(q.Limit.ValueInt64()), Period: q.Period.ValueString()}
	}
	for _, s := range m.Stages {
		in.Stages = append(in.Stages, datadack.PlanStage{API: s.API.ValueString(), Stage: s.Stage.ValueString()})
	}
	return in
}

// NewUsagePlan is the datadack_api_usage_plan resource.
func NewUsagePlan() resource.Resource {
	return &kind[planModel]{name: "api_usage_plan", what: "usage plan", importAs: []string{"id"},
		updatable: []string{"name", "description", "throttle", "quota", "api_key_ids", "stages"},
		schema: schema.Schema{
			MarkdownDescription: "Which API keys work for which stages, and how much each key may use them. The limits count for routes with `api_key_required`.",
			Attributes: map[string]schema.Attribute{
				"id":          fw.Computed("The plan's id."),
				"name":        name("plan"),
				"description": description("plan"),
				"throttle":    schema.SingleNestedAttribute{MarkdownDescription: "The limit of each key. More requests are answered with 429.", Optional: true, Attributes: limitFields()},
				"quota": schema.SingleNestedAttribute{MarkdownDescription: "How many requests each key has in a period.", Optional: true, Attributes: map[string]schema.Attribute{
					"limit":  schema.Int64Attribute{MarkdownDescription: "The number of requests.", Required: true, Validators: []validator.Int64{int64validator.AtLeast(1)}},
					"period": schema.StringAttribute{MarkdownDescription: "`DAY`, `WEEK` or `MONTH`.", Required: true, Validators: []validator.String{stringvalidator.OneOf("DAY", "WEEK", "MONTH")}},
				}},
				"api_key_ids": fw.OptionalSet("The ids of the `datadack_api_key`s in the plan. Others are taken out."),
				"stages": schema.SetNestedAttribute{MarkdownDescription: "The stages that the keys work for. Others are taken out.", Optional: true, Validators: []validator.Set{setvalidator.SizeAtLeast(1)},
					NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{
						"api_id": schema.StringAttribute{MarkdownDescription: "The id of a `datadack_api`.", Required: true},
						"stage":  schema.StringAttribute{MarkdownDescription: "The name of its stage, such as `$default`.", Required: true},
					}}},
			},
		},
		create: func(ctx context.Context, c *datadack.Client, m *planModel) (bool, error) {
			v, err := c.APIs.CreatePlan(ctx, m.input())
			if v == nil {
				return false, err
			}
			m.from(v)
			return true, err
		},
		read: func(ctx context.Context, c *datadack.Client, m *planModel) error {
			v, err := c.APIs.GetPlan(ctx, m.ID.ValueString())
			if err == nil {
				m.from(v)
			}
			return err
		},
		update: func(ctx context.Context, c *datadack.Client, m *planModel) error {
			v, err := c.APIs.UpdatePlan(ctx, m.ID.ValueString(), m.input())
			if err == nil {
				m.from(v)
			}
			return err
		},
		remove: func(ctx context.Context, c *datadack.Client, m *planModel) error {
			return c.APIs.DeletePlan(ctx, m.ID.ValueString())
		},
	}
}
