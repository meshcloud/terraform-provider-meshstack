package provider

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"

	"github.com/hashicorp/terraform-plugin-framework-timetypes/timetypes"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/objectplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/meshcloud/meshstack-cli/client"
	clientTypes "github.com/meshcloud/meshstack-cli/client/types"
	"github.com/meshcloud/meshstack-cli/client/types/hal"

	"github.com/meshcloud/terraform-provider-meshstack/internal/types/generic"
)

var (
	_ resource.Resource                = &apiKeyResource{}
	_ resource.ResourceWithConfigure   = &apiKeyResource{}
	_ resource.ResourceWithModifyPlan  = &apiKeyResource{}
	_ resource.ResourceWithImportState = &apiKeyResource{}
)

func NewApiKeyResource() resource.Resource {
	return &apiKeyResource{}
}

type apiKeyResource struct {
	meshApiKeyClient client.MeshApiKeyClient
}

func (r *apiKeyResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_api_key"
}

func (r *apiKeyResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	resp.Diagnostics.Append(configureProviderClient(req.ProviderData, func(providerClient client.Client) {
		r.meshApiKeyClient = providerClient.ApiKey
	})...)
}

func (r *apiKeyResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages a meshStack API key.\n\n" +
			"The first apply after an import rotates the secret. The old secret stops working." + previewDisclaimer(),

		Attributes: map[string]schema.Attribute{
			"metadata": schema.SingleNestedAttribute{
				Required:            true,
				MarkdownDescription: "API key metadata.",
				Attributes: map[string]schema.Attribute{
					"owned_by_workspace": schema.StringAttribute{
						Required:            true,
						MarkdownDescription: "Identifier of the workspace that owns the API key.",
						PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
					},
					"uuid": schema.StringAttribute{
						Computed:            true,
						MarkdownDescription: "UUID of the API key (server-generated).",
						PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
					},
				},
			},

			"spec": schema.SingleNestedAttribute{
				Required:            true,
				MarkdownDescription: "API key specification.",
				Attributes: map[string]schema.Attribute{
					"display_name": schema.StringAttribute{
						Required:            true,
						MarkdownDescription: "Display name of the API key.",
					},
					"permissions": schema.SetAttribute{
						Required:    true,
						ElementType: types.StringType,
						MarkdownDescription: "Permissions assigned to the API key. " +
							"See [API Permissions](https://docs.meshcloud.io/api/authentication/api-permissions/) for detailed documentation. " +
							"Each permission exists as a workspace-scoped variant, an admin-scoped (`ADM_`-prefixed) variant, or both. " +
							"`ADM_`-prefixed permissions grant access across all workspaces. " +
							"`MANAGED_`-prefixed permissions grant cross-workspace access scoped to resources managed by the API key's workspace (e.g. building block definitions, landing zones, or platforms it owns). " +
							"In the list below, `[ADM_]` marks an optional prefix, `(MANAGED_|ADM_)` a prefix that is one of the alternatives, and `(DELETE|LIST|SAVE)` one of the actions." +
							permissionsMarkdown(),
						Validators: []validator.Set{
							setvalidator.ValueStringsAre(
								apiPermissionValidator(),
							),
						},
					},
					"expires_at": schema.StringAttribute{
						Optional:            true,
						MarkdownDescription: "Expiry date of the API key in the format `YYYY-MM-DD`, e.g. `2027-06-30`. The key works through the end of that day in UTC; `status.expires_at` shows the resulting time. If omitted, the key never expires. Setting an expiry is recommended for security best practices. Changing this rotates the secret and a new client_secret is returned.",
						Validators: []validator.String{
							stringvalidator.RegexMatches(regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`), "must be a date in the format YYYY-MM-DD"),
						},
					},
				},
			},

			"status": schema.SingleNestedAttribute{
				Computed:            true,
				MarkdownDescription: "API key status.",
				PlanModifiers:       []planmodifier.Object{objectplanmodifier.UseStateForUnknown()},
				Attributes: map[string]schema.Attribute{
					"client_id": schema.StringAttribute{
						Computed:            true,
						MarkdownDescription: "The client ID used for authentication.",
						PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
					},
					"client_secret": schema.StringAttribute{
						Computed:            true,
						Sensitive:           true,
						MarkdownDescription: "The client secret for authentication. Stored in state after creation and rotated when `expires_at` changes. The API only returns this value on create and on secret rotation. An import leaves it empty, so the first apply after an import rotates the secret.",
						PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
					},
					"expires_at": schema.StringAttribute{
						Computed:            true,
						CustomType:          timetypes.RFC3339Type{},
						MarkdownDescription: "The time from which meshStack rejects the API key, in RFC 3339 format. A key works through the day of `spec.expires_at` in UTC, so this is the start of the next day in UTC: `2027-06-30` gives `2027-07-01T00:00:00Z`. Empty for a key that never expires.",
						PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
					},
				},
			},
		},
	}
}

func (r *apiKeyResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.State.Raw.IsNull() || req.Plan.Raw.IsNull() {
		return
	}

	expiresAtPath := path.Root("spec").AtName("expires_at")
	clientSecretPath := path.Root("status").AtName("client_secret")
	var planExpiresAt, stateExpiresAt, stateClientSecret types.String
	resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, expiresAtPath, &planExpiresAt)...)
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, expiresAtPath, &stateExpiresAt)...)
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, clientSecretPath, &stateClientSecret)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// An expires_at known only at apply time may still rotate the secret. Terraform re-plans with the
	// known value then, and rejects a client_secret that was known here but turns unknown there.
	if planExpiresAt.IsUnknown() || planExpiresAt.ValueString() != stateExpiresAt.ValueString() {
		resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, clientSecretPath, types.StringUnknown())...)
		resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("status").AtName("expires_at"), timetypes.NewRFC3339Unknown())...)
	} else if stateClientSecret.IsNull() {
		resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, clientSecretPath, types.StringUnknown())...)
	}
}

func (r *apiKeyResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	plan := generic.Get[*client.MeshApiKey](ctx, req.Plan, &resp.Diagnostics, apiKeyConverterOptions(generic.WithSetUnknownValueToZero())...)
	if resp.Diagnostics.HasError() {
		return
	}

	created, err := r.meshApiKeyClient.Create(ctx, *plan)
	if err != nil {
		resp.Diagnostics.AddError("Unable to create API key", err.Error())
		return
	}

	resp.Diagnostics.Append(generic.Set(ctx, &resp.State, created, apiKeyConverterOptions()...)...)
}

func (r *apiKeyResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	uuid := generic.GetAttribute[string](ctx, req.State, path.Root("metadata").AtName("uuid"), &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	apiKey, err := r.meshApiKeyClient.Read(ctx, uuid)
	if err != nil {
		resp.Diagnostics.AddError("Unable to read API key", err.Error())
		return
	}

	if apiKey == nil {
		resp.State.RemoveResource(ctx)
		return
	}

	// The API never returns client_secret on Read; preserve it from state.
	if apiKey.Status != nil && apiKey.Status.ClientSecret == nil {
		stateSecret := generic.GetAttribute[*string](ctx, req.State, path.Root("status").AtName("client_secret"), &resp.Diagnostics)
		if resp.Diagnostics.HasError() {
			return
		}
		apiKey.Status.ClientSecret = stateSecret
	}

	resp.Diagnostics.Append(generic.Set(ctx, &resp.State, apiKey, apiKeyConverterOptions()...)...)
}

func (r *apiKeyResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	plan := generic.Get[*client.MeshApiKey](ctx, req.Plan, &resp.Diagnostics, apiKeyConverterOptions(generic.WithSetUnknownValueToZero())...)
	var planSpec, stateSpec types.Object
	resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root("spec"), &planSpec)...)
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("spec"), &stateSpec)...)
	stateSecret := generic.GetAttribute[*string](ctx, req.State, path.Root("status").AtName("client_secret"), &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	apiKey, err := r.updateOrRead(ctx, *plan, !planSpec.Equal(stateSpec))
	if err != nil {
		resp.Diagnostics.AddError("Unable to update API key", err.Error())
		return
	}

	if apiKey.Status.ClientSecret == nil {
		apiKey.Status.ClientSecret = stateSecret
	}
	if apiKey.Status.ClientSecret == nil {
		apiKey, err = apiKey.RotateSecret(ctx)
		if errors.Is(err, hal.ErrNoLink) {
			resp.Diagnostics.AddError("Unable to rotate the secret of API key",
				fmt.Sprintf("meshStack offers no secret rotation for API key %s. An expired key cannot be rotated: set a new spec.expires_at.", *plan.Metadata.Uuid))
			return
		} else if err != nil {
			resp.Diagnostics.AddError("Unable to rotate the secret of API key", err.Error())
			return
		}
	}

	resp.Diagnostics.Append(generic.Set(ctx, &resp.State, apiKey, apiKeyConverterOptions()...)...)
}

func (r *apiKeyResource) updateOrRead(ctx context.Context, plan client.MeshApiKey, specChanged bool) (client.MeshApiKey, error) {
	if specChanged {
		return r.meshApiKeyClient.Update(ctx, plan)
	}
	apiKey, err := r.meshApiKeyClient.Read(ctx, *plan.Metadata.Uuid)
	if err != nil {
		return client.MeshApiKey{}, err
	}
	if apiKey == nil {
		return client.MeshApiKey{}, fmt.Errorf("API key %s does not exist", *plan.Metadata.Uuid)
	}
	return *apiKey, nil
}

func (r *apiKeyResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	uuid := generic.GetAttribute[string](ctx, req.State, path.Root("metadata").AtName("uuid"), &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := r.meshApiKeyClient.Delete(ctx, uuid); err != nil {
		resp.Diagnostics.AddError("Unable to delete API key", err.Error())
	}
}

func (r *apiKeyResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("metadata").AtName("uuid"), req, resp)
}

func apiKeyConverterOptions(opts ...generic.ConverterOption) generic.ConverterOptions {
	return slices.Concat(timeConverters, generic.ConverterOptions{generic.WithSliceTypeAsSet(clientTypes.IsSet)}, opts)
}

func permissionsMarkdown() string {
	return client.Permissions.MarkdownString()
}
