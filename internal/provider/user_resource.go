package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/meshcloud/meshstack-cli/client"

	"github.com/meshcloud/terraform-provider-meshstack/internal/types/generic"
)

var (
	_ resource.Resource                = &userResource{}
	_ resource.ResourceWithConfigure   = &userResource{}
	_ resource.ResourceWithImportState = &userResource{}
)

func NewUserResource() resource.Resource {
	return &userResource{}
}

type userResource struct {
	meshUserClient client.MeshUserClient
}

func (r *userResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_user"
}

func (r *userResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	resp.Diagnostics.Append(configureProviderClient(req.ProviderData, func(client client.Client) {
		r.meshUserClient = client.User
	})...)
}

func (r *userResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "A meshUser. Grant the user access with `meshstack_workspace_user_binding`, " +
			"`meshstack_project_user_binding` or `meshstack_workspace_user_group_member`.\n\n" +
			"~> Needs an API key with the admin permissions `ADM_USER_LIST`, `ADM_USER_SAVE` and `ADM_USER_DELETE`. " +
			"meshStack rejects creating and updating users when SCIM provisioning manages its users.\n\n" +
			"~> **Deletion:** Deleting the user removes all of its role bindings and group memberships, " +
			"and deletes its login in meshStack's identity provider.",

		Attributes: map[string]schema.Attribute{
			"ref": meshRefByName(meshRefOptions{
				Kind:        client.MeshObjectKind.User,
				Description: "Reference to this user, can be used as `user_ref` in `meshstack_workspace_user_group_member`.",
				Output:      true,
			}),

			"metadata": schema.SingleNestedAttribute{
				MarkdownDescription: "Identifiers of the user.",
				Required:            true,
				Attributes: map[string]schema.Attribute{
					"name": requiredReplaceOnChangeString("Username of the user. A workspace user group lists its members by it, " +
						"and a user binding names the user by it in `subject.name`."),
					"uuid": schema.StringAttribute{
						MarkdownDescription: "UUID of the user.",
						Computed:            true,
						PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
					},
				},
			},

			"spec": schema.SingleNestedAttribute{
				MarkdownDescription: "Profile of the user.",
				Required:            true,
				Attributes: map[string]schema.Attribute{
					"email":      schema.StringAttribute{MarkdownDescription: "Email address of the user.", Required: true},
					"first_name": schema.StringAttribute{MarkdownDescription: "First name of the user.", Required: true},
					"last_name":  schema.StringAttribute{MarkdownDescription: "Last name of the user.", Required: true},
					"euid": schema.StringAttribute{
						MarkdownDescription: "External user ID, which meshStack uses to find the user in the cloud platforms.",
						Optional:            true,
					},
					"tags": tagsAttribute(tagsOptions{Kind: client.MeshObjectKind.User}),
				},
			},

			"status": schema.SingleNestedAttribute{
				MarkdownDescription: "Information meshStack keeps about the user.",
				Computed:            true,
				Attributes: map[string]schema.Attribute{
					"lifecycle": schema.SingleNestedAttribute{
						MarkdownDescription: "Lifecycle of the user.",
						Computed:            true,
						Attributes: map[string]schema.Attribute{
							"state": schema.StringAttribute{
								MarkdownDescription: "`ACTIVE`, or `DEACTIVATED` for a user your identity provider has deactivated.",
								Computed:            true,
							},
						},
					},
					"last_login": schema.StringAttribute{
						MarkdownDescription: "When the user last signed in to meshPanel. Null for a user who has never signed in.",
						Computed:            true,
					},
				},
			},
		},
	}
}

func (r *userResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	plan := generic.Get[userModel](ctx, req.Plan, &resp.Diagnostics, generic.WithSetUnknownValueToZero())
	if resp.Diagnostics.HasError() {
		return
	}
	create := plan.meshUser()

	user, err := r.meshUserClient.Create(ctx, create)
	if err != nil {
		resp.Diagnostics.AddError(fmt.Sprintf("Could not create user '%s'", create.Metadata.Name), err.Error())
		return
	}

	user.Spec.Tags = create.Spec.Tags
	resp.Diagnostics.Append(generic.Set(ctx, &resp.State, newUserModel(user))...)
}

func (r *userResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var username string
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("metadata").AtName("name"), &username)...)
	if resp.Diagnostics.HasError() {
		return
	}

	user, err := r.meshUserClient.Read(ctx, username)
	if err != nil {
		resp.Diagnostics.AddError(fmt.Sprintf("Could not read user '%s'", username), err.Error())
		return
	}
	if user == nil {
		resp.State.RemoveResource(ctx)
		return
	}

	user.Spec.Tags = reconcileTrackedTags(ctx, req.State, path.Root("spec").AtName("tags"), user.Spec.Tags, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(generic.Set(ctx, &resp.State, newUserModel(*user))...)
}

func (r *userResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	plan := generic.Get[userModel](ctx, req.Plan, &resp.Diagnostics, generic.WithSetUnknownValueToZero())
	if resp.Diagnostics.HasError() {
		return
	}
	update := plan.meshUser()

	user, err := r.meshUserClient.Update(ctx, update)
	if err != nil {
		resp.Diagnostics.AddError(fmt.Sprintf("Could not update user '%s'", update.Metadata.Name), err.Error())
		return
	}

	user.Spec.Tags = update.Spec.Tags
	resp.Diagnostics.Append(generic.Set(ctx, &resp.State, newUserModel(user))...)
}

func (r *userResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var username string
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("metadata").AtName("name"), &username)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := r.meshUserClient.Delete(ctx, username); err != nil {
		resp.Diagnostics.AddError(fmt.Sprintf("Could not delete user '%s'", username), err.Error())
	}
}

func (r *userResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("metadata").AtName("name"), req.ID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("spec").AtName("tags"), map[string][]string{})...)
}
