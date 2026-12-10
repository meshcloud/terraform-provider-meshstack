package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/objectplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/meshcloud/meshstack-cli/client"
	clientTypes "github.com/meshcloud/meshstack-cli/client/types"
	"github.com/meshcloud/meshstack-cli/client/types/enum"

	"github.com/meshcloud/terraform-provider-meshstack/internal/types/generic"
	"github.com/meshcloud/terraform-provider-meshstack/internal/validators"
)

const mailboxDescription = "A mailbox is an e-mail address with the topics it is for. " +
	"meshStack sends e-mails to the mailboxes of a notification topic, such as `NEW_TENANT`. " +
	"meshStack sends no e-mails for a contact topic, such as `SECURITY_ADVISORIES_AND_BREAKING_CHANGES`: " +
	"its mailboxes tell meshcloud whom to contact. " +
	"The API key needs the admin permissions for mailboxes."

var (
	mailboxPlatformNotificationTopics = enum.Of(
		client.MeshMailboxTopicNewTenant,
		client.MeshMailboxTopicTenantMarkedForDeletion,
		client.MeshMailboxTopicReplicationFailed,
		client.MeshMailboxTopicQuotaRequest,
	)
	mailboxOrganizationContactTopics = enum.Of(
		client.MeshMailboxTopicProductReleasesAndUpdates,
		client.MeshMailboxTopicSecurityAdvisoriesAndBreakingChanges,
		client.MeshMailboxTopicFinopsAndBilling,
	)
)

var (
	_ resource.Resource                = &mailboxResource{}
	_ resource.ResourceWithConfigure   = &mailboxResource{}
	_ resource.ResourceWithImportState = &mailboxResource{}
)

func NewMailboxResource() resource.Resource {
	return &mailboxResource{}
}

type mailboxResource struct {
	client client.MeshMailboxClient
}

func (r *mailboxResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_mailbox"
}

func (r *mailboxResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	resp.Diagnostics.Append(configureProviderClient(req.ProviderData, func(providerClient client.Client) {
		r.client = providerClient.Mailbox
	})...)
}

func (r *mailboxResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	platformRef := schema.NestedAttributeObject{
		Validators: []validator.Object{
			validators.DiscriminatedAttributesValidator{
				Discriminator: "kind",
				RequiredFor: map[string]string{
					client.MeshObjectKind.PlatformType: "name",
					client.MeshObjectKind.Platform:     "uuid",
				},
			},
		},
		Attributes: map[string]schema.Attribute{
			"kind": schema.StringAttribute{
				MarkdownDescription: "Kind of the platform ref, `" + client.MeshObjectKind.PlatformType + "` (default) or `" + client.MeshObjectKind.Platform + "`. " +
					"An entry with a platform type covers every platform of that type, also the ones added later.",
				Optional: true,
				Computed: true,
				Default:  stringdefault.StaticString(client.MeshObjectKind.PlatformType),
				Validators: []validator.String{
					stringvalidator.OneOf(client.MeshObjectKind.PlatformType, client.MeshObjectKind.Platform),
				},
			},
			"name": schema.StringAttribute{
				MarkdownDescription: "Identifier (`metadata.name`) of the platform type, for example `AZURE`. " +
					"Required when `kind = \"" + client.MeshObjectKind.PlatformType + "\"`, must be omitted for `kind = \"" + client.MeshObjectKind.Platform + "\"`. " +
					"Assigning the platform type's whole `ref` sets this and `kind` together.",
				Optional: true,
				Validators: []validator.String{
					stringvalidator.ExactlyOneOf(
						path.MatchRelative().AtParent().AtName("name"),
						path.MatchRelative().AtParent().AtName("uuid"),
					),
				},
			},
			"uuid": schema.StringAttribute{
				MarkdownDescription: "UUID (`metadata.uuid`) of the platform. " +
					"Required when `kind = \"" + client.MeshObjectKind.Platform + "\"`, must be omitted for `kind = \"" + client.MeshObjectKind.PlatformType + "\"`. " +
					"Assigning the platform's whole `ref` sets this and `kind` together.",
				Optional: true,
			},
		},
	}

	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages a meshMailbox in meshStack. " + mailboxDescription + previewDisclaimer(),

		Attributes: map[string]schema.Attribute{
			"metadata": schema.SingleNestedAttribute{
				MarkdownDescription: "Metadata of the mailbox.",
				Computed:            true,
				PlanModifiers:       []planmodifier.Object{objectplanmodifier.UseStateForUnknown()},
				Attributes: map[string]schema.Attribute{
					"uuid": schema.StringAttribute{
						MarkdownDescription: "Unique identifier of the mailbox. Assigned by meshStack on creation.",
						Computed:            true,
					},
				},
			},
			"spec": schema.SingleNestedAttribute{
				MarkdownDescription: "Specification of the mailbox.",
				Required:            true,
				Attributes: map[string]schema.Attribute{
					"email": schema.StringAttribute{
						MarkdownDescription: "E-mail address of the mailbox. Several mailboxes can have the same address.",
						Required:            true,
					},
					"topics": schema.SetAttribute{
						MarkdownDescription: "Topics the mailbox is for, at least one. " +
							"Notification topics about platforms, meshStack sends e-mails for them: " + mailboxPlatformNotificationTopics.Markdown() + ". " +
							"Contact topic about platforms: " + client.MeshMailboxTopicPlatformOperations.Markdown() + ". " +
							"Contact topics about the whole organization: " + mailboxOrganizationContactTopics.Markdown() + ".",
						ElementType: types.StringType,
						Required:    true,
						Validators: []validator.Set{
							setvalidator.SizeAtLeast(1),
							setvalidator.ValueStringsAre(stringvalidator.OneOf(client.MeshMailboxTopics.Strings()...)),
						},
					},
					"platform_refs": schema.SetNestedAttribute{
						MarkdownDescription: "Platforms the mailbox is for, each of them a whole platform type or one individual platform. " +
							"Each is best written as the `ref` of the platform type or platform, for example `meshstack_platform_type.my_type.ref` or `meshstack_platform.my_azure.ref`. " +
							"Required and must be non-empty if one of the topics is about platforms. Must be empty otherwise.",
						Optional:     true,
						Computed:     true,
						Default:      emptySetDefault(platformRef),
						NestedObject: platformRef,
					},
				},
			},
		},
	}
}

func mailboxConverterOptions() generic.ConverterOptions {
	return generic.ConverterOptions{generic.WithSliceTypeAsSet(clientTypes.IsSet)}
}

func (r *mailboxResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	plan := generic.Get[client.MeshMailbox](ctx, req.Plan, &resp.Diagnostics, mailboxConverterOptions().Append(generic.WithSetUnknownValueToZero())...)
	if resp.Diagnostics.HasError() {
		return
	}
	created, err := r.client.Create(ctx, plan)
	if err != nil {
		resp.Diagnostics.AddError("Error creating meshMailbox", err.Error())
		return
	}
	resp.Diagnostics.Append(generic.Set(ctx, &resp.State, created, mailboxConverterOptions()...)...)
}

func (r *mailboxResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	uuid := generic.GetAttribute[string](ctx, req.State, path.Root("metadata").AtName("uuid"), &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	mailbox, err := r.client.Read(ctx, uuid)
	if err != nil {
		resp.Diagnostics.AddError("Error reading meshMailbox", fmt.Sprintf("Reading mailbox '%s' failed: %s", uuid, err.Error()))
		return
	} else if mailbox == nil {
		resp.State.RemoveResource(ctx)
		return
	}
	resp.Diagnostics.Append(generic.Set(ctx, &resp.State, *mailbox, mailboxConverterOptions()...)...)
}

func (r *mailboxResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	plan := generic.Get[client.MeshMailbox](ctx, req.Plan, &resp.Diagnostics, mailboxConverterOptions()...)
	if resp.Diagnostics.HasError() {
		return
	}
	updated, err := r.client.Update(ctx, plan)
	if err != nil {
		resp.Diagnostics.AddError("Error updating meshMailbox", fmt.Sprintf("Updating mailbox '%s' failed: %s", *plan.Metadata.Uuid, err.Error()))
		return
	}
	resp.Diagnostics.Append(generic.Set(ctx, &resp.State, updated, mailboxConverterOptions()...)...)
}

func (r *mailboxResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	uuid := generic.GetAttribute[string](ctx, req.State, path.Root("metadata").AtName("uuid"), &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.Delete(ctx, uuid); err != nil {
		resp.Diagnostics.AddError("Error deleting meshMailbox", fmt.Sprintf("Deleting mailbox '%s' failed: %s", uuid, err.Error()))
	}
}

func (r *mailboxResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("metadata").AtName("uuid"), req, resp)
}
