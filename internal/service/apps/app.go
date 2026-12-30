// Package apps holds web apps from GitHub, their hostnames and certificates.
package apps

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	datadack "github.com/DataDack/datadack-go"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	fw "github.com/DataDack/terraform-provider-datadack/internal/framework"
)

type appModel struct {
	ID          types.String `tfsdk:"id"`
	Repository  types.String `tfsdk:"repository"`
	Name        types.String `tfsdk:"name"`
	Branch      types.String `tfsdk:"branch"`
	Framework   types.String `tfsdk:"framework"`
	Root        types.String `tfsdk:"root_directory"`
	Install     types.String `tfsdk:"install_command"`
	Build       types.String `tfsdk:"build_command"`
	Output      types.String `tfsdk:"output_directory"`
	NodeVersion types.String `tfsdk:"node_version"`
	Env         types.Map    `tfsdk:"environment"`
	Subdomain   types.String `tfsdk:"subdomain"`
	URL         types.String `tfsdk:"url"`
	SetupURL    types.String `tfsdk:"setup_pull_request_url"`
}

func (m *appModel) from(v *datadack.App) {
	m.ID, m.Name, m.Branch = types.StringValue(v.ID), types.StringValue(v.Name), types.StringValue(v.Branch)
	if repository := v.RepoOwner + "/" + v.RepoName; !strings.EqualFold(m.Repository.ValueString(), repository) {
		m.Repository = types.StringValue(repository)
	}
	if m.Framework.IsNull() && m.Subdomain.IsNull() { // after an import; DataDack may store another name for the same framework
		m.Framework = fw.OptionalString(v.Framework)
	}
	m.Root, m.Install, m.Build = fw.OptionalString(v.RootDir), fw.OptionalString(v.InstallCommand), fw.OptionalString(v.BuildCommand)
	m.Output, m.NodeVersion = types.StringValue(v.OutputDir), fw.OptionalString(v.NodeVersion)
	m.Subdomain, m.URL, m.SetupURL = types.StringValue(v.Subdomain), types.StringValue(v.URL), types.StringValue(v.SetupURL)
}

func (m *appModel) build() datadack.AppBuild {
	return datadack.AppBuild{RootDir: m.Root.ValueString(), InstallCommand: m.Install.ValueString(), BuildCommand: m.Build.ValueString(), OutputDir: m.Output.ValueString(), NodeVersion: m.NodeVersion.ValueString()}
}

func texts(in types.Map) map[string]string {
	out := map[string]string{}
	for k, v := range in.Elements() {
		out[k] = v.(types.String).ValueString()
	}
	return out
}

func makeApp(ctx context.Context, c *datadack.Client, m *appModel) (bool, error) {
	owner, name, _ := strings.Cut(m.Repository.ValueString(), "/")
	github, err := c.Apps.Connection(ctx, owner)
	if err != nil {
		return false, err
	}
	if github == nil {
		return false, fmt.Errorf("the account has no GitHub connection to %q. Connect it once in the console, under Apps, and give it the repository %s", owner, m.Repository.ValueString())
	}
	want := m.Subdomain
	v, err := c.Apps.Create(ctx, datadack.AppCreate{InstallationID: github.InstallationID, RepoOwner: owner, RepoName: name, Name: m.Name.ValueString(), Branch: m.Branch.ValueString(),
		Framework: m.Framework.ValueString(), AppBuild: m.build(), Env: texts(m.Env)})
	if err != nil {
		return false, err
	}
	m.from(v)
	if !want.IsUnknown() && want.ValueString() != v.Subdomain {
		if v, err = c.Apps.SetSubdomain(ctx, v.ID, want.ValueString()); err != nil {
			return true, err
		}
	}
	// What the pull request became is not in the answers above.
	if v, err = c.Apps.Get(ctx, v.ID); err != nil {
		return true, err
	}
	m.from(v)
	if v.SetupError != "" {
		return true, fw.Warning{Title: "The app cannot be built yet", Detail: "DataDack could not open the pull request that adds the build to " + m.Repository.ValueString() + ": " + v.SetupError + "\n\nThe app's page in the console can try it again."}
	}
	return true, nil
}

func readApp(ctx context.Context, c *datadack.Client, m *appModel) error {
	v, err := c.Apps.Get(ctx, m.ID.ValueString())
	if err != nil {
		return err
	}
	m.from(v)
	if m.Env.IsNull() {
		return nil
	}
	// Only the names can be read.
	names, err := c.Apps.EnvNames(ctx, v.ID)
	if err != nil {
		return err
	}
	had, now := m.Env.Elements(), map[string]attr.Value{}
	for _, name := range names {
		if now[name] = had[name]; had[name] == nil {
			now[name] = types.StringValue("")
		}
	}
	m.Env = types.MapValueMust(types.StringType, now)
	return nil
}

func changeApp(ctx context.Context, c *datadack.Client, m *appModel) error {
	id, plan := m.ID.ValueString(), *m
	if !m.Env.IsNull() {
		if err := c.Apps.SetEnv(ctx, id, texts(m.Env)); err != nil {
			return err
		}
	}
	if _, err := c.Apps.Update(ctx, id, datadack.AppUpdate{Name: m.Name.ValueString(), Branch: m.Branch.ValueString(), AppBuild: m.build()}); err != nil {
		return err
	}
	v, err := c.Apps.SetSubdomain(ctx, id, m.Subdomain.ValueString())
	if err != nil {
		return err
	}
	m.from(v)
	// Terraform does not allow another value than the planned one. The next
	// refresh finds what changed meanwhile.
	if !plan.URL.IsUnknown() {
		m.URL = plan.URL
	}
	m.SetupURL = plan.SetupURL
	return nil
}

// appResource also says that the address is not known yet when its first part
// changes.
type appResource struct{ *fw.Kind[appModel] }

func (appResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.State.Raw.IsNull() || req.Plan.Raw.IsNull() {
		return
	}
	var had, will types.String
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("subdomain"), &had)...)
	resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root("subdomain"), &will)...)
	if !had.Equal(will) {
		resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("url"), types.StringUnknown())...)
	}
}

func chosen(description string, rules ...validator.String) schema.StringAttribute {
	return schema.StringAttribute{MarkdownDescription: description, Optional: true, Computed: true, Validators: rules,
		PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()}}
}

func text(description string) schema.StringAttribute {
	return schema.StringAttribute{MarkdownDescription: description, Optional: true, Validators: []validator.String{
		stringvalidator.RegexMatches(regexp.MustCompile(`^\S(.*\S)?$`), "must not be empty, or begin or end with a space")}}
}

// NewApp is the datadack_app resource.
func NewApp() resource.Resource {
	return appResource{&fw.Kind[appModel]{TypeName: "app", What: "app", ImportAs: []string{"id"},
		Fields: []string{"name", "branch", "root_directory", "install_command", "build_command", "output_directory", "node_version", "environment", "subdomain"},
		Attrs: schema.Schema{
			MarkdownDescription: "A web app that DataDack builds from a GitHub repository and serves.\n\n" +
				"Connect GitHub to the account once in the console, under Apps. " +
				"Creating the app opens a pull request in the repository, which adds the build as a GitHub workflow. Merge it, and DataDack deploys the app then and after every push to `branch`. " +
				"Terraform does not wait for this, and does not deploy: changes of the build and of `environment` are for the next deployment.\n\n" +
				"Destroying the app takes it off the web. The repository stays as it is.",
			Attributes: map[string]schema.Attribute{
				"id": fw.Computed("The app's id."),
				"repository": fw.Fixed("The GitHub repository, as `owner/name`.",
					stringvalidator.RegexMatches(regexp.MustCompile(`^[A-Za-z0-9-]+/[A-Za-z0-9._-]+$`), "must be like owner/name")),
				"name":             chosen("The app's name. The repository's by default.", fw.NameRules()...),
				"branch":           chosen("The branch to deploy. The repository's default branch by default.", stringvalidator.LengthAtLeast(1)),
				"framework":        fw.Replaced("What the app is made with, such as `nextjs`, `astro` or `react`. DataDack looks at the repository when this is not set.", stringvalidator.LengthAtLeast(1)),
				"root_directory":   text("The directory of the app in the repository. The top by default."),
				"install_command":  text("What installs the packages. The framework's by default."),
				"build_command":    text("What builds the app. The framework's by default."),
				"output_directory": chosen("Where the build puts the files to serve. The framework's by default. Removing this line keeps the last one.", stringvalidator.LengthAtLeast(1)),
				"node_version":     schema.StringAttribute{MarkdownDescription: "The version of Node.js: `20`, `22` or `24`. DataDack chooses it by default.", Optional: true, Validators: []validator.String{stringvalidator.OneOf("20", "22", "24")}},
				"environment": schema.MapAttribute{MarkdownDescription: "All environment variables of the app, for its build and for itself. Without this line Terraform leaves them alone. " +
					"DataDack never gives out a value, so Terraform notices when somebody else adds or removes a variable, but not when they change one.", ElementType: types.StringType, Optional: true, Sensitive: true},
				"subdomain": chosen("The first part of the address that DataDack gives the app. It is made of the name by default. A change moves the app at once, and the old address stops working.",
					stringvalidator.RegexMatches(regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{1,61}[a-z0-9])$`), "must be 3 to 63 small letters, digits and hyphens")),
				"url":                    fw.Computed("The app's address. It answers after the first deployment."),
				"setup_pull_request_url": fw.Computed("The pull request to merge. Empty when the repository has the build already."),
			},
		},
		Make: makeApp, Look: readApp, Change: changeApp,
		Drop: func(ctx context.Context, c *datadack.Client, m *appModel) error {
			return c.Apps.Delete(ctx, m.ID.ValueString())
		},
	}}
}
