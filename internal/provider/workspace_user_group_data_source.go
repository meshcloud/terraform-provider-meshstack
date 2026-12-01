package provider

import (
	"context"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/datasourcevalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/meshcloud/meshstack-cli/client"
)

var (
	_ datasource.DataSource                     = &workspaceUserGroupDataSource{}
	_ datasource.DataSourceWithConfigure        = &workspaceUserGroupDataSource{}
	_ datasource.DataSourceWithConfigValidators = &workspaceUserGroupDataSource{}
)

func NewWorkspaceUserGroupDataSource() datasource.DataSource {
	return &workspaceUserGroupDataSource{}
}

type workspaceUserGroupDataSource struct {
	meshWorkspaceUserGroupClient client.MeshWorkspaceUserGroupClient
}

func (d *workspaceUserGroupDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_workspace_user_group"
}

func (d *workspaceUserGroupDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	resp.Diagnostics.Append(configureProviderClient(req.ProviderData, func(client client.Client) {
		d.meshWorkspaceUserGroupClient = client.WorkspaceUserGroup
	})...)
}

func (d *workspaceUserGroupDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	attributes := workspaceUserGroupDataSourceAttributes()
	metadata := asFilter(attributes["metadata"], "owned_by_workspace")
	metadata.Attributes["name"] = schema.StringAttribute{
		MarkdownDescription: "Identifier of the workspace user group. Set it together with `metadata.owned_by_workspace` to read the group directly.",
		Optional:            true,
		Computed:            true,
		Validators:          []validator.String{stringvalidator.AlsoRequires(path.MatchRoot("metadata").AtName("owned_by_workspace"))},
	}
	attributes["metadata"] = metadata
	attributes["spec"] = asFilter(attributes["spec"], "egid", "display_name")

	resp.Schema = schema.Schema{
		MarkdownDescription: "Read the one workspace user group that matches what you set in `metadata` and `spec`. " +
			"Set `metadata.name` together with `metadata.owned_by_workspace`, or look the group up by `spec.egid` " +
			"or `spec.display_name`. It fails unless exactly one group matches.\n\n" +
			"meshStack keeps every global group, which your identity provider synchronizes through SCIM, in a built-in " +
			"workspace with the fixed identifier `meshcloud-global-partner`. This identifier is the same in every meshStack. " +
			"`metadata.owned_by_workspace` shows it for a global group, also when the group has roles in your admin workspace.\n\n" +
			"`spec.egid` finds a group that your identity provider created through SCIM, whose `metadata.name` meshStack generates. " +
			"Pass `metadata.name` on as `subject.name` of a `meshstack_workspace_group_binding` or `meshstack_project_group_binding`.",

		Attributes: attributes,
	}
}

func (d *workspaceUserGroupDataSource) ConfigValidators(_ context.Context) []datasource.ConfigValidator {
	return []datasource.ConfigValidator{
		datasourcevalidator.AtLeastOneOf(
			path.MatchRoot("metadata").AtName("name"),
			path.MatchRoot("metadata").AtName("owned_by_workspace"),
			path.MatchRoot("spec").AtName("egid"),
			path.MatchRoot("spec").AtName("display_name"),
		),
	}
}

func workspaceUserGroupDataSourceAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		"ref": workspaceUserGroupRefOutput(),
		"metadata": schema.SingleNestedAttribute{
			MarkdownDescription: "Identifiers of the workspace user group.",
			Computed:            true,
			Attributes: map[string]schema.Attribute{
				"name":               computedString("Identifier of the workspace user group."),
				"owned_by_workspace": computedString("Identifier of the workspace that owns the group."),
			},
		},
		"spec": schema.SingleNestedAttribute{
			MarkdownDescription: "Configuration of the workspace user group.",
			Computed:            true,
			Attributes: map[string]schema.Attribute{
				"display_name": computedString("Name of the group as meshPanel shows it."),
				"egid":         computedString("Identifier of the group in the system it comes from, such as your identity provider."),
				"members": schema.SetAttribute{
					MarkdownDescription: "Usernames of the group's members.",
					Computed:            true,
					ElementType:         types.StringType,
				},
				"tags": tagsAttribute(tagsOptions{Kind: client.MeshObjectKind.WorkspaceUserGroup, Output: true}),
			},
		},
		"status": schema.SingleNestedAttribute{
			MarkdownDescription: "Information meshStack keeps about the group.",
			Computed:            true,
			Attributes: map[string]schema.Attribute{
				"source_system": computedString("System that manages the group, such as `SCIM` for a group your identity provider synchronizes."),
				"disabled_usernames": schema.SetAttribute{
					MarkdownDescription: "Members whose user is disabled, for example by SCIM.",
					Computed:            true,
					ElementType:         types.StringType,
				},
			},
		},
	}
}

func (d *workspaceUserGroupDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var filter workspaceUserGroupFilter
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("metadata").AtName("name"), &filter.Name)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("metadata").AtName("owned_by_workspace"), &filter.OwnedByWorkspace)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("spec").AtName("egid"), &filter.Egid)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("spec").AtName("display_name"), &filter.DisplayName)...)
	if resp.Diagnostics.HasError() {
		return
	}

	candidates, err := d.candidates(ctx, filter)
	if err != nil {
		resp.Diagnostics.AddError("Unable to read workspace user groups", err.Error())
		return
	}
	group := onlyMatch("workspace user group", "`spec.egid`, or `metadata.name` with `metadata.owned_by_workspace`",
		filter, candidates, filter.matches, func(group client.MeshWorkspaceUserGroup) string {
			return fmt.Sprintf("%s (%q)", client.NewMeshWorkspaceUserGroupId(group.Metadata.OwnedByWorkspace, group.Metadata.Name), group.Spec.DisplayName)
		}, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, newWorkspaceUserGroupModel(ctx, group, &resp.Diagnostics))...)
}

func (d *workspaceUserGroupDataSource) candidates(ctx context.Context, filter workspaceUserGroupFilter) ([]client.MeshWorkspaceUserGroup, error) {
	if filter.Name == nil {
		return d.meshWorkspaceUserGroupClient.List(ctx, filter.listFilter())
	}
	group, err := d.meshWorkspaceUserGroupClient.Read(ctx, client.NewMeshWorkspaceUserGroupId(*filter.OwnedByWorkspace, *filter.Name))
	if err != nil || group == nil {
		return nil, err
	}
	return []client.MeshWorkspaceUserGroup{*group}, nil
}

type workspaceUserGroupFilter struct {
	Name             *string
	OwnedByWorkspace *string
	Egid             *string
	DisplayName      *string
}

func (filter workspaceUserGroupFilter) listFilter() client.MeshWorkspaceUserGroupFilter {
	return client.MeshWorkspaceUserGroupFilter{
		WorkspaceIdentifier: valueOrEmpty(filter.OwnedByWorkspace),
		Egid:                valueOrEmpty(filter.Egid),
		DisplayName:         valueOrEmpty(filter.DisplayName),
	}
}

func (filter workspaceUserGroupFilter) matches(group client.MeshWorkspaceUserGroup) bool {
	return (filter.Name == nil || group.Metadata.Name == *filter.Name) &&
		(filter.OwnedByWorkspace == nil || group.Metadata.OwnedByWorkspace == *filter.OwnedByWorkspace) &&
		(filter.Egid == nil || group.Spec.Egid != nil && *group.Spec.Egid == *filter.Egid) &&
		(filter.DisplayName == nil || strings.EqualFold(group.Spec.DisplayName, *filter.DisplayName))
}

func (filter workspaceUserGroupFilter) String() string {
	var set []string
	for _, attribute := range []struct {
		name  string
		value *string
	}{
		{"metadata.name", filter.Name},
		{"metadata.owned_by_workspace", filter.OwnedByWorkspace},
		{"spec.egid", filter.Egid},
		{"spec.display_name", filter.DisplayName},
	} {
		if attribute.value != nil {
			set = append(set, fmt.Sprintf("%s = %q", attribute.name, *attribute.value))
		}
	}
	return strings.Join(set, " and ")
}

func newWorkspaceUserGroupModel(ctx context.Context, group client.MeshWorkspaceUserGroup, diags *diag.Diagnostics) workspaceUserGroupModel {
	members, membersDiags := types.SetValueFrom(ctx, types.StringType, group.Spec.Members)
	diags.Append(membersDiags...)
	return workspaceUserGroupModel{
		Ref: newWorkspaceUserGroupRef(group.Metadata.OwnedByWorkspace, group.Metadata.Name),
		Metadata: workspaceUserGroupMetadataModel{
			Name:             group.Metadata.Name,
			OwnedByWorkspace: group.Metadata.OwnedByWorkspace,
		},
		Spec: workspaceUserGroupSpecModel{
			DisplayName: group.Spec.DisplayName,
			Egid:        group.Spec.Egid,
			Members:     members,
			Tags:        group.Spec.Tags,
		},
		Status: newWorkspaceUserGroupStatusModel(&group),
	}
}
