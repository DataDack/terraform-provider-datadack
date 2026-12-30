package apigateway

import (
	"context"
	"regexp"
	"strings"

	datadack "github.com/DataDack/datadack-go"
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/objectvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	fw "github.com/DataDack/terraform-provider-datadack/internal/framework"
)

type apiModel struct {
	ID          types.String `tfsdk:"id"`
	Name        types.String `tfsdk:"name"`
	Description types.String `tfsdk:"description"`
	Enabled     types.Bool   `tfsdk:"enabled"`
	CORS        *corsModel   `tfsdk:"cors"`
	Endpoint    types.String `tfsdk:"endpoint"`
}

type corsModel struct {
	Origins       types.Set   `tfsdk:"allow_origins"`
	Methods       types.Set   `tfsdk:"allow_methods"`
	Headers       types.Set   `tfsdk:"allow_headers"`
	ExposeHeaders types.Set   `tfsdk:"expose_headers"`
	MaxAge        types.Int64 `tfsdk:"max_age_seconds"`
	Credentials   types.Bool  `tfsdk:"allow_credentials"`
}

func (m *apiModel) from(v *datadack.API) {
	m.ID, m.Name, m.Description = types.StringValue(v.ID), types.StringValue(v.Name), fw.OptionalString(v.Description)
	m.Enabled, m.Endpoint, m.CORS = types.BoolValue(!v.Disabled), types.StringValue(v.Endpoint), nil
	if c := v.CORS; c != nil {
		m.CORS = &corsModel{fw.SetOf(c.Origins), fw.SetOf(c.Methods), fw.SetOf(c.Headers), fw.SetOf(c.ExposeHeaders), types.Int64Value(int64(c.MaxAge)), types.BoolValue(c.Credentials)}
	}
}

func (m *apiModel) input() datadack.APIConfig {
	in := datadack.APIConfig{Name: m.Name.ValueString(), Description: m.Description.ValueString(), Disabled: !m.Enabled.ValueBool()}
	if c := m.CORS; c != nil {
		in.CORS = &datadack.APICORS{Origins: fw.Strings(c.Origins), Methods: fw.Strings(c.Methods), Headers: fw.Strings(c.Headers), ExposeHeaders: fw.Strings(c.ExposeHeaders), MaxAge: int(c.MaxAge.ValueInt64()), Credentials: c.Credentials.ValueBool()}
	}
	return in
}

// NewAPI is the datadack_api resource.
func NewAPI() resource.Resource {
	return &fw.Kind[apiModel]{TypeName: "api", What: "API", ImportAs: []string{"id"},
		Fields: []string{"name", "description", "enabled", "cors"},
		Attrs: schema.Schema{
			MarkdownDescription: "An HTTP API: a web address whose routes call functions and other web servers.\n\n" +
				"A request goes to the `datadack_api_route` that matches it, and from there to the route's `datadack_api_integration`. " +
				"An API comes with the stage `$default`, which answers at `endpoint` and always serves the routes as they are, so a small API needs no other stage.",
			Attributes: map[string]schema.Attribute{
				"id":          fw.Computed("The API's id."),
				"name":        name("API"),
				"description": description("API"),
				"enabled":     schema.BoolAttribute{MarkdownDescription: "Whether the API answers. `false` refuses every request. `true` by default.", Optional: true, Computed: true, Default: booldefault.StaticBool(true)},
				"cors": schema.SingleNestedAttribute{MarkdownDescription: "Lets web pages of other sites call the API. Without it, browsers refuse that.", Optional: true, Attributes: map[string]schema.Attribute{
					"allow_origins":     schema.SetAttribute{MarkdownDescription: "The sites, such as `https://example.com`, or `*` for all.", Required: true, ElementType: types.StringType, Validators: []validator.Set{setvalidator.SizeAtLeast(1)}},
					"allow_methods":     fw.OptionalSet("The methods, such as `GET`, or `*`."),
					"allow_headers":     fw.OptionalSet("The headers that a page may send, or `*`."),
					"expose_headers":    fw.OptionalSet("The headers of an answer that a page may read."),
					"max_age_seconds":   schema.Int64Attribute{MarkdownDescription: "How long a browser remembers this, up to 86400. 0 by default.", Optional: true, Computed: true, Default: int64default.StaticInt64(0), Validators: []validator.Int64{int64validator.Between(0, 86400)}},
					"allow_credentials": schema.BoolAttribute{MarkdownDescription: "Whether a page may send cookies. `false` by default.", Optional: true, Computed: true, Default: booldefault.StaticBool(false)},
				}},
				"endpoint": fw.Computed("The API's address."),
			},
		},
		Make: func(ctx context.Context, c *datadack.Client, m *apiModel) (bool, error) {
			v, err := c.APIs.Create(ctx, m.input())
			if err != nil {
				return false, err
			}
			m.from(v)
			return true, nil
		},
		Look: func(ctx context.Context, c *datadack.Client, m *apiModel) error {
			v, err := c.APIs.Get(ctx, m.ID.ValueString())
			if err == nil {
				m.from(v)
			}
			return err
		},
		Change: func(ctx context.Context, c *datadack.Client, m *apiModel) error {
			v, err := c.APIs.Update(ctx, m.ID.ValueString(), m.input())
			if err == nil {
				m.from(v)
			}
			return err
		},
		Drop: func(ctx context.Context, c *datadack.Client, m *apiModel) error {
			return c.APIs.Delete(ctx, m.ID.ValueString())
		},
	}
}

type integrationModel struct {
	ID          types.String `tfsdk:"id"`
	API         types.String `tfsdk:"api_id"`
	Description types.String `tfsdk:"description"`
	Function    types.String `tfsdk:"function_name"`
	URL         types.String `tfsdk:"url"`
}

func (m *integrationModel) from(v *datadack.APIIntegration) {
	m.ID, m.Description = types.StringValue(v.ID), fw.OptionalString(v.Description)
	m.Function, m.URL = types.StringNull(), types.StringNull()
	switch v.Type {
	case datadack.IntegrationFunction:
		m.Function = types.StringValue(functionOf(v.URI))
	case datadack.IntegrationHTTP:
		m.URL = types.StringValue(v.URI)
	}
}

// functionOf is the name in what the console and other tools may write.
func functionOf(uri string) string {
	if _, name, ok := strings.Cut(uri, ":function:"); ok {
		return name
	}
	return uri
}

func (m *integrationModel) input() datadack.APIIntegration {
	in := datadack.APIIntegration{Type: datadack.IntegrationFunction, URI: m.Function.ValueString(), Description: m.Description.ValueString()}
	if m.Function.IsNull() {
		in.Type, in.URI = datadack.IntegrationHTTP, m.URL.ValueString()
	}
	return in
}

var (
	functionRule = stringvalidator.RegexMatches(regexp.MustCompile(`^([a-zA-Z0-9_-]|\$\{stageVariables\.[a-zA-Z0-9_]+\})+$`), "must be a function's name")
	hostRule     = stringvalidator.RegexMatches(regexp.MustCompile(`^https?://[^/?#\s]+$`), "must be http:// or https:// and a host without a path, because the path of the request is kept")
)

// NewIntegration is the datadack_api_integration resource.
func NewIntegration() resource.Resource {
	return &fw.Kind[integrationModel]{TypeName: "api_integration", What: "integration", ImportAs: []string{"api_id", "id"},
		Fields: []string{"description", "function_name", "url"},
		Attrs: schema.Schema{
			MarkdownDescription: "What answers the requests of an API's routes: a `datadack_function` or a web server. Set `function_name` or `url`.\n\n" +
				"Both may have variables of the stage in them, written as `${stageVariables.name}`, so that each stage calls something else.",
			Attributes: map[string]schema.Attribute{
				"id":            fw.Computed("The integration's id."),
				"api_id":        apiID(),
				"description":   description("integration"),
				"function_name": schema.StringAttribute{MarkdownDescription: "The function to call, in the same account.", Optional: true, Validators: []validator.String{functionRule, stringvalidator.ExactlyOneOf(path.MatchRoot("url"))}},
				"url":           schema.StringAttribute{MarkdownDescription: "The web server to pass requests to, such as `https://example.com`. The path of the request is kept.", Optional: true, Validators: []validator.String{hostRule}},
			},
		},
		Make: func(ctx context.Context, c *datadack.Client, m *integrationModel) (bool, error) {
			v, err := c.APIs.CreateIntegration(ctx, m.API.ValueString(), m.input())
			if err != nil {
				return false, err
			}
			m.from(v)
			return true, nil
		},
		Look: func(ctx context.Context, c *datadack.Client, m *integrationModel) error {
			v, err := c.APIs.GetIntegration(ctx, m.API.ValueString(), m.ID.ValueString())
			if err == nil {
				m.from(v)
			}
			return err
		},
		Change: func(ctx context.Context, c *datadack.Client, m *integrationModel) error {
			v, err := c.APIs.UpdateIntegration(ctx, m.API.ValueString(), m.ID.ValueString(), m.input())
			if err == nil {
				m.from(v)
			}
			return err
		},
		Drop: func(ctx context.Context, c *datadack.Client, m *integrationModel) error {
			return c.APIs.DeleteIntegration(ctx, m.API.ValueString(), m.ID.ValueString())
		},
	}
}

type routeModel struct {
	ID             types.String `tfsdk:"id"`
	API            types.String `tfsdk:"api_id"`
	Key            types.String `tfsdk:"route_key"`
	Integration    types.String `tfsdk:"integration_id"`
	Authorization  types.String `tfsdk:"authorization"`
	Authorizer     types.String `tfsdk:"authorizer_id"`
	Scopes         types.Set    `tfsdk:"scopes"`
	APIKeyRequired types.Bool   `tfsdk:"api_key_required"`
}

func (m *routeModel) from(v *datadack.APIRoute) {
	m.ID, m.Key, m.Integration = types.StringValue(v.ID), types.StringValue(v.Key), fw.OptionalString(v.IntegrationID())
	m.Authorizer, m.Scopes, m.APIKeyRequired = types.StringNull(), fw.SetOf(v.Scopes), types.BoolValue(v.APIKeyRequired)
	switch v.Authorization {
	case datadack.RouteSigned:
		m.Authorization = types.StringValue("signed")
	case datadack.RouteJWT, datadack.RouteCustom:
		m.Authorization, m.Authorizer = types.StringValue("authorizer"), fw.OptionalString(v.AuthorizerID)
	default:
		m.Authorization = types.StringValue("none")
	}
}

// input asks what the authorizer is, because a route that names another type
// than its authorizer's refuses every request.
func (m *routeModel) input(ctx context.Context, c *datadack.Client) (in datadack.APIRoute, err error) {
	in = datadack.APIRoute{Key: m.Key.ValueString(), Target: datadack.IntegrationTarget(m.Integration.ValueString()), Scopes: fw.Strings(m.Scopes), APIKeyRequired: m.APIKeyRequired.ValueBool(), Authorization: datadack.RouteOpen}
	switch m.Authorization.ValueString() {
	case "signed":
		in.Authorization = datadack.RouteSigned
	case "authorizer":
		in.AuthorizerID = m.Authorizer.ValueString()
		a, err := c.APIs.GetAuthorizer(ctx, m.API.ValueString(), in.AuthorizerID)
		if err != nil {
			return in, err
		}
		in.Authorization = datadack.RouteCustom
		if a.Type == datadack.AuthorizerJWT {
			in.Authorization = datadack.RouteJWT
		}
	}
	return in, nil
}

// routeResource also checks which fields go together.
type routeResource struct{ *fw.Kind[routeModel] }

func (routeResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var m routeModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() || m.Authorization.IsUnknown() || m.Authorizer.IsUnknown() {
		return
	}
	uses := m.Authorization.ValueString() == "authorizer"
	if uses == m.Authorizer.IsNull() {
		resp.Diagnostics.AddAttributeError(path.Root("authorizer_id"), "authorizer_id and authorization go together", `Set authorizer_id together with authorization = "authorizer", or neither.`)
	}
	if !uses && !m.Scopes.IsNull() {
		resp.Diagnostics.AddAttributeError(path.Root("scopes"), "scopes need an authorizer", `Only a route with authorization = "authorizer" can ask for scopes.`)
	}
}

var routeKey = regexp.MustCompile(`^(\$default|(ANY|GET|POST|PUT|PATCH|DELETE|HEAD|OPTIONS) /([A-Za-z0-9._~\-/]|\{[A-Za-z0-9._\-]+\+?\})*)$`)

// NewRoute is the datadack_api_route resource.
func NewRoute() resource.Resource {
	return routeResource{&fw.Kind[routeModel]{TypeName: "api_route", What: "route", ImportAs: []string{"api_id", "id"},
		Fields: []string{"route_key", "integration_id", "authorization", "authorizer_id", "scopes", "api_key_required"},
		Attrs: schema.Schema{
			MarkdownDescription: "Says which requests of an API go to which integration, and who may send them.",
			Attributes: map[string]schema.Attribute{
				"id":     fw.Computed("The route's id."),
				"api_id": apiID(),
				"route_key": schema.StringAttribute{MarkdownDescription: "The method, or `ANY`, and the path, such as `GET /pets/{id}`. `{proxy+}` stands for the rest of a path. `$default` is for all that no other route matches.",
					Required: true, Validators: []validator.String{stringvalidator.RegexMatches(routeKey, "must be $default, or a method in capitals, a space and a path, like GET /pets/{id}")}},
				"integration_id": schema.StringAttribute{MarkdownDescription: "The id of the `datadack_api_integration` that answers.", Required: true},
				"authorization": schema.StringAttribute{MarkdownDescription: "Who may call it: `none` for everyone, which is the default, `signed` for requests that are signed with an access key of the account, or `authorizer` for those that `authorizer_id` lets in.",
					Optional: true, Computed: true, Default: stringdefault.StaticString("none"), Validators: []validator.String{stringvalidator.OneOf("none", "signed", "authorizer")}},
				"authorizer_id":    schema.StringAttribute{MarkdownDescription: "The id of a `datadack_api_authorizer` of the same API.", Optional: true},
				"scopes":           fw.OptionalSet("What a token must allow, for an authorizer with `jwt`."),
				"api_key_required": schema.BoolAttribute{MarkdownDescription: "Whether a caller must also send a `datadack_api_key` in the header `X-Api-Key`. The key must be in a `datadack_api_usage_plan` with the stage. `false` by default.", Optional: true, Computed: true, Default: booldefault.StaticBool(false)},
			},
		},
		Make: func(ctx context.Context, c *datadack.Client, m *routeModel) (bool, error) {
			in, err := m.input(ctx, c)
			if err != nil {
				return false, err
			}
			v, err := c.APIs.CreateRoute(ctx, m.API.ValueString(), in)
			if err != nil {
				return false, err
			}
			m.from(v)
			return true, nil
		},
		Look: func(ctx context.Context, c *datadack.Client, m *routeModel) error {
			v, err := c.APIs.GetRoute(ctx, m.API.ValueString(), m.ID.ValueString())
			if err == nil {
				m.from(v)
			}
			return err
		},
		Change: func(ctx context.Context, c *datadack.Client, m *routeModel) error {
			in, err := m.input(ctx, c)
			if err != nil {
				return err
			}
			v, err := c.APIs.UpdateRoute(ctx, m.API.ValueString(), m.ID.ValueString(), in)
			if err == nil {
				m.from(v)
			}
			return err
		},
		Drop: func(ctx context.Context, c *datadack.Client, m *routeModel) error {
			return c.APIs.DeleteRoute(ctx, m.API.ValueString(), m.ID.ValueString())
		},
	}}
}

type authorizerModel struct {
	ID       types.String `tfsdk:"id"`
	API      types.String `tfsdk:"api_id"`
	Name     types.String `tfsdk:"name"`
	JWT      *jwtModel    `tfsdk:"jwt"`
	Function types.String `tfsdk:"function_name"`
	Sources  types.List   `tfsdk:"identity_sources"`
}

type jwtModel struct {
	Issuer   types.String `tfsdk:"issuer"`
	Audience types.Set    `tfsdk:"audience"`
}

const bearer = "$request.header.Authorization"

func (m *authorizerModel) from(v *datadack.APIAuthorizer) {
	m.ID, m.Name = types.StringValue(v.ID), types.StringValue(v.Name)
	m.JWT, m.Function = nil, types.StringNull()
	sources := v.Sources
	if v.Type == datadack.AuthorizerJWT {
		m.JWT = &jwtModel{}
		if v.JWT != nil {
			m.JWT = &jwtModel{types.StringValue(v.JWT.Issuer), fw.SetOf(v.JWT.Audience)}
		}
		if len(sources) == 0 { // the gateway then looks there
			sources = []string{bearer}
		}
	} else {
		m.Function = types.StringValue(functionOf(v.Function))
	}
	m.Sources = fw.ListOf(sources)
}

func (m *authorizerModel) input() datadack.APIAuthorizer {
	in := datadack.APIAuthorizer{Name: m.Name.ValueString(), Type: datadack.AuthorizerFunction, Function: m.Function.ValueString(), Simple: true, Sources: fw.Strings(m.Sources)}
	if m.JWT != nil {
		in.Type, in.Simple, in.JWT = datadack.AuthorizerJWT, false, &datadack.JWTConfig{Issuer: m.JWT.Issuer.ValueString(), Audience: fw.Strings(m.JWT.Audience)}
	}
	return in
}

// authorizerResource also replaces an authorizer that becomes another kind,
// because its routes name the kind too.
type authorizerResource struct{ *fw.Kind[authorizerModel] }

func (authorizerResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.State.Raw.IsNull() || req.Plan.Raw.IsNull() {
		return
	}
	var had, will types.String
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("function_name"), &had)...)
	resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root("function_name"), &will)...)
	if had.IsNull() != will.IsNull() {
		resp.RequiresReplace = append(resp.RequiresReplace, path.Root("function_name"))
	}
}

// NewAuthorizer is the datadack_api_authorizer resource.
func NewAuthorizer() resource.Resource {
	return authorizerResource{&fw.Kind[authorizerModel]{TypeName: "api_authorizer", What: "authorizer", ImportAs: []string{"api_id", "id"},
		Fields: []string{"name", "jwt", "function_name", "identity_sources"},
		Attrs: schema.Schema{
			MarkdownDescription: "Decides who may call the routes of an API that name it. Set `jwt` to check the tokens of a sign-in service, or `function_name` to ask a function.\n\n" +
				"The function gets the request as its event, and answers `{\"isAuthorized\": true}` or `false`, or with an IAM policy. " +
				"Going from one to the other replaces the authorizer, which only works when no route names it.",
			Attributes: map[string]schema.Attribute{
				"id":     fw.Computed("The authorizer's id."),
				"api_id": apiID(),
				"name":   name("authorizer"),
				"jwt": schema.SingleNestedAttribute{MarkdownDescription: "Lets in tokens (JWT) that a sign-in service signed.", Optional: true, Validators: []validator.Object{objectvalidator.ExactlyOneOf(path.MatchRoot("function_name"))}, Attributes: map[string]schema.Attribute{
					"issuer":   schema.StringAttribute{MarkdownDescription: "The address of the service, as its tokens name it.", Required: true, Validators: []validator.String{stringvalidator.RegexMatches(regexp.MustCompile(`^https://\S+$`), "must be an https:// address")}},
					"audience": schema.SetAttribute{MarkdownDescription: "Whom the tokens must be for. One of them is enough.", Required: true, ElementType: types.StringType, Validators: []validator.Set{setvalidator.SizeAtLeast(1)}},
				}},
				"function_name":    schema.StringAttribute{MarkdownDescription: "The function to ask, in the same account.", Optional: true, Validators: []validator.String{stringvalidator.RegexMatches(regexp.MustCompile(`^[a-zA-Z0-9_-]+$`), "must be a function's name")}},
				"identity_sources": sources(),
			},
		},
		Make: func(ctx context.Context, c *datadack.Client, m *authorizerModel) (bool, error) {
			v, err := c.APIs.CreateAuthorizer(ctx, m.API.ValueString(), m.input())
			if err != nil {
				return false, err
			}
			m.from(v)
			return true, nil
		},
		Look: func(ctx context.Context, c *datadack.Client, m *authorizerModel) error {
			v, err := c.APIs.GetAuthorizer(ctx, m.API.ValueString(), m.ID.ValueString())
			if err == nil {
				m.from(v)
			}
			return err
		},
		Change: func(ctx context.Context, c *datadack.Client, m *authorizerModel) error {
			v, err := c.APIs.UpdateAuthorizer(ctx, m.API.ValueString(), m.ID.ValueString(), m.input())
			if err == nil {
				m.from(v)
			}
			return err
		},
		Drop: func(ctx context.Context, c *datadack.Client, m *authorizerModel) error {
			return c.APIs.DeleteAuthorizer(ctx, m.API.ValueString(), m.ID.ValueString())
		},
	}}
}
