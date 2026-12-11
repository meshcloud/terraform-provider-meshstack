package provider

import (
	"cmp"
	"context"
	"slices"

	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/meshcloud/meshstack-cli/client"
	"github.com/meshcloud/meshstack-cli/client/types/enum"

	"github.com/meshcloud/terraform-provider-meshstack/internal/types/generic"
)

var (
	_ datasource.DataSource              = &mailboxesDataSource{}
	_ datasource.DataSourceWithConfigure = &mailboxesDataSource{}
)

func NewMailboxesDataSource() datasource.DataSource {
	return &mailboxesDataSource{}
}

type mailboxesDataSource struct {
	client client.MeshMailboxClient
}

func (d *mailboxesDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_mailboxes"
}

func (d *mailboxesDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	resp.Diagnostics.Append(configureProviderClient(req.ProviderData, func(providerClient client.Client) {
		d.client = providerClient.Mailbox
	})...)
}

func (d *mailboxesDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Lists the meshMailboxes of meshStack, with optional filters. " + mailboxDescription + previewDisclaimer(),

		Attributes: map[string]schema.Attribute{
			"topic": schema.SetAttribute{
				MarkdownDescription: "Only return mailboxes that have at least one of these topics: " + client.MeshMailboxTopics.Markdown() + ".",
				ElementType:         types.StringType,
				Optional:            true,
				Validators: []validator.Set{
					setvalidator.ValueStringsAre(stringvalidator.OneOf(client.MeshMailboxTopics.Strings()...)),
				},
			},
			"email": schema.StringAttribute{
				MarkdownDescription: "Only return mailboxes with exactly this e-mail address.",
				Optional:            true,
			},
			"mailboxes": schema.ListNestedAttribute{
				MarkdownDescription: "Matching mailboxes, ordered by `metadata.uuid`.",
				Computed:            true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"metadata": schema.SingleNestedAttribute{
							MarkdownDescription: "Metadata of the mailbox.",
							Computed:            true,
							Attributes: map[string]schema.Attribute{
								"uuid": computedString("Unique identifier of the mailbox."),
							},
						},
						"spec": schema.SingleNestedAttribute{
							MarkdownDescription: "Specification of the mailbox.",
							Computed:            true,
							Attributes: map[string]schema.Attribute{
								"email": computedString("E-mail address of the mailbox."),
								"topics": schema.SetAttribute{
									MarkdownDescription: "Topics the mailbox is for.",
									ElementType:         types.StringType,
									Computed:            true,
								},
								"platform_refs": schema.SetNestedAttribute{
									MarkdownDescription: "Platforms the mailbox is for, each of them a whole platform type or one individual platform. Empty if no topic is about platforms.",
									Computed:            true,
									NestedObject: schema.NestedAttributeObject{
										Attributes: map[string]schema.Attribute{
											"kind": computedString("Kind of the platform ref, `" + client.MeshObjectKind.PlatformType + "` or `" + client.MeshObjectKind.Platform + "`."),
											"name": computedString("Identifier of the platform type. Null for a platform."),
											"uuid": computedString("UUID of the platform. Null for a platform type."),
										},
									},
								},
							},
						},
					},
				},
			},
		},
	}
}

func (d *mailboxesDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	filter := client.MeshMailboxFilter{
		Topic: generic.GetAttribute[[]enum.Entry[client.MeshMailboxTopic]](ctx, req.Config, path.Root("topic"), &resp.Diagnostics),
		Email: generic.GetAttribute[*string](ctx, req.Config, path.Root("email"), &resp.Diagnostics),
	}
	if resp.Diagnostics.HasError() {
		return
	}

	listed, err := d.client.List(ctx, filter)
	if err != nil {
		resp.Diagnostics.AddError("Unable to list meshMailboxes", err.Error())
		return
	}
	mailboxes := append([]client.MeshMailbox{}, listed...)
	slices.SortFunc(mailboxes, func(a, b client.MeshMailbox) int {
		return cmp.Compare(*a.Metadata.Uuid, *b.Metadata.Uuid)
	})

	resp.Diagnostics.Append(generic.SetAttributeTo(ctx, &resp.State, path.Root("mailboxes"), mailboxes, mailboxConverterOptions()...)...)
}
