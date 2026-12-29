package provider

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/function"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/meshcloud/meshstack-cli/client"
	"github.com/meshcloud/meshstack-cli/pkg/auth"
	"github.com/meshcloud/meshstack-cli/pkg/setting"

	"github.com/meshcloud/terraform-provider-meshstack/internal/util/logging"
)

var _ provider.ProviderWithFunctions = &MeshStackProvider{}

const gitHubRepo = "meshcloud/terraform-provider-meshstack"

type MeshStackProvider struct {
	// version is set to the provider version on release, "dev" when the
	// provider is built and ran locally, and "test" when running acceptance
	// testing.
	version string
	// clientFactory is helpful when injecting mocked clients during testing,
	// by default, newProviderClient is run.
	clientFactory func(ctx context.Context, data MeshStackProviderModel, providerVersion string, diags *diag.Diagnostics) client.Client
}

func (p *MeshStackProvider) Metadata(_ context.Context, _ provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "meshstack"
	resp.Version = p.version
}

func (p *MeshStackProvider) Schema(_ context.Context, _ provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manage meshStack resources." + agentContextNote(),
		Attributes:          map[string]schema.Attribute{},
	}
	for key, attribute := range modelAttributes {
		resp.Schema.Attributes[key] = schema.StringAttribute{
			MarkdownDescription: attribute.MarkdownDescription(),
			Optional:            true,
			Sensitive:           attribute.Sensitive,
		}
	}
}

func (p *MeshStackProvider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	slog.SetDefault(slog.New(logging.SlogHandler{MessagePrefix: "meshstack: "}))
	if strings.Contains(p.version, "+dev.") {
		resp.Diagnostics.AddWarning("meshStack provider snapshot build",
			fmt.Sprintf("This is the snapshot build %s of the meshStack provider, built from the main branch.", p.version))
	}
	var data MeshStackProviderModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	providerClient := p.clientFactory(ctx, data, p.version, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	configured := configuredProvider{
		client: providerClient,
		resolveWorkspace: func(ctx context.Context) (string, error) {
			workspace, err := data.Lookup(ctx, setting.Workspace.EnvKey())
			if workspace != "" || err != nil {
				return workspace, err
			}
			return os.Getenv(setting.Workspace.EnvKey()), nil
		},
	}
	resp.DataSourceData = configured
	resp.ResourceData = configured
}

type configuredProvider struct {
	client           client.Client
	resolveWorkspace func(ctx context.Context) (string, error)
}

func configureProviderClient(providerData any, consumer func(client client.Client)) diag.Diagnostics {
	return configureProvider(providerData, func(configured configuredProvider) {
		consumer(configured.client)
	})
}

func configureProvider(providerData any, consumer func(configured configuredProvider)) (diags diag.Diagnostics) {
	if providerData == nil {
		// do nothing as Terraform calls Configure without providerData
		return
	}
	if configured, ok := providerData.(configuredProvider); ok {
		consumer(configured)
	} else {
		diags.AddError(
			"Unexpected Provider Client type",
			fmt.Sprintf("Expected type %T, got: %T. Please report this issue to the provider developers.", configuredProvider{}, providerData),
		)
	}
	return
}

func newProviderClient(ctx context.Context, data MeshStackProviderModel, providerVersion string, diags *diag.Diagnostics) client.Client {
	providerClient, err := auth.ResolveClient(ctx, auth.ResolveClientOptions{
		Version:        providerVersion,
		GitHubRepo:     gitHubRepo,
		SettingSources: setting.SingleSource(data),
		// The outcome of a `tofu plan` or `tofu apply` must not depend on your profile's default workspace.
		IgnoreDefaultWorkspace: true,
	})
	if err != nil {
		diags.AddError("Failed to create meshStack client", err.Error()+
			"\n\nAI agents: https://docs.meshcloud.io/agent-context/access.md explains which login to use and the roles it needs.")
	}
	return providerClient
}

func (p *MeshStackProvider) Resources(_ context.Context) []func() resource.Resource {
	return []func() resource.Resource{
		NewProjectResource,
		NewTenantResource,
		NewProjectUserBindingResource,
		NewProjectGroupBindingResource,
		NewWorkspaceUserBindingResource,
		NewWorkspaceGroupBindingResource,
		NewWorkspaceResource,
		NewWorkspaceTagsResource,
		NewWorkspaceTagResource,
		NewProjectTagsResource,
		NewProjectTagResource,
		NewWorkspaceTagValueResource,
		NewProjectTagValueResource,
		NewWorkspaceUserGroupResource,
		NewWorkspaceUserGroupMemberResource,
		NewUserResource,
		NewBuildingBlockResource,
		NewBuildingBlockDefinitionResource,
		NewTagDefinitionResource,
		NewLandingZoneResource,
		NewPlatformResource,
		NewPaymentMethodResource,
		NewLocationResource,
		NewMailboxResource,
		NewPlatformTypeResource,
		NewIntegrationResource,
		NewBuildingBlockRunnerResource,
		NewApiKeyResource,
	}
}

func (p *MeshStackProvider) DataSources(_ context.Context) []func() datasource.DataSource {
	return []func() datasource.DataSource{
		NewBuildingBlockDataSource,
		NewBuildingBlocksDataSource,
		NewBuildingBlockDefinitionDataSource,
		NewBuildingBlockDefinitionsDataSource,
		NewBuildingBlockRunnerDataSource,
		NewMeshStackInstanceDataSource,
		NewProjectDataSource,
		NewProjectsDataSource,
		NewProjectUserBindingDataSource,
		NewProjectGroupBindingDataSource,
		NewWorkspaceDataSource,
		NewWorkspaceUserBindingDataSource,
		NewWorkspaceGroupBindingDataSource,
		NewWorkspaceUserGroupDataSource,
		NewUserDataSource,
		NewUsersDataSource,
		NewTenantDataSource,
		NewTagDefinitionDataSource,
		NewTagDefinitionsDataSource,
		NewTenantsDataSource,
		NewLandingZoneDataSource,
		NewLandingZonesDataSource,
		NewPlatformDataSource,
		NewPlatformsDataSource,
		NewPaymentMethodDataSource,
		NewLocationDataSource,
		NewMailboxesDataSource,
		NewIntegrationsDataSource,
		NewPlatformTypesDataSource,
		NewPlatformTypeDataSource,
		NewServiceInstanceDataSource,
		NewServiceInstancesDataSource,
	}
}

func (p *MeshStackProvider) Functions(_ context.Context) []func() function.Function {
	return []func() function.Function{
		NewLoadImageFileFunction,
		NewLoadFileFunction,
		NewEncodeFileFunction,
		NewNonEphemeralSecretFunction,
		NewBuildingBlockOutputFunction,
	}
}

type providerOption func(*MeshStackProvider)

func New(version string, opts ...providerOption) func() provider.Provider {
	return func() provider.Provider {
		p := &MeshStackProvider{
			version:       version,
			clientFactory: newProviderClient,
		}
		for _, opt := range opts {
			opt(p)
		}
		return p
	}
}
