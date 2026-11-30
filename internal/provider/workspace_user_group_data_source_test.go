package provider

import (
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
	"github.com/meshcloud/meshstack-cli/client"
)

func TestAccWorkspaceUserGroupDataSource(t *testing.T) {
	suffix := acctest.RandString(8)
	vars := hclStepVars{"suffix": suffix, "seeded_username": seededUsername}
	dataSourceAddress := "data.meshstack_workspace_user_group.example"

	ApplyAndTest(t, resource.TestCase{
		Steps: []resource.TestStep{
			{
				Config: hclStep(t, "data-sources/workspace_user_group", 1, vars),
			},
			{
				Config: hclStep(t, "data-sources/workspace_user_group", 2, vars),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(dataSourceAddress, tfjsonpath.New("metadata").AtMapKey("owned_by_workspace"), knownvalue.StringExact("test-ws-"+suffix)),
					statecheck.ExpectKnownValue(dataSourceAddress, tfjsonpath.New("ref"), knownvalue.ObjectExact(map[string]knownvalue.Check{
						"kind":               knownvalue.StringExact(client.MeshObjectKind.WorkspaceUserGroup),
						"owned_by_workspace": knownvalue.StringExact("test-ws-" + suffix),
						"name":               knownvalue.StringExact("my-user-group"),
					})),
					statecheck.ExpectKnownValue(dataSourceAddress, tfjsonpath.New("spec").AtMapKey("display_name"), knownvalue.StringExact("My User Group")),
					statecheck.ExpectKnownValue(dataSourceAddress, tfjsonpath.New("spec").AtMapKey("members"), knownvalue.SetExact([]knownvalue.Check{knownvalue.StringExact(seededUsername)})),
					statecheck.ExpectKnownValue(dataSourceAddress, tfjsonpath.New("status").AtMapKey("disabled_usernames"), knownvalue.SetExact([]knownvalue.Check{})),
				},
			},
		},
	})
}

func TestAccWorkspaceUserGroupDataSourceLookup(t *testing.T) {
	suffix := acctest.RandString(8)
	vars := hclStepVars{"suffix": suffix}

	ApplyAndTest(t, resource.TestCase{
		Steps: []resource.TestStep{
			{
				Config: hclStep(t, "data-sources/workspace_user_group/lookup", 1, vars),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("data.meshstack_workspace_user_group.by_egid", tfjsonpath.New("ref"), knownvalue.ObjectExact(map[string]knownvalue.Check{
						"kind":               knownvalue.StringExact(client.MeshObjectKind.WorkspaceUserGroup),
						"owned_by_workspace": knownvalue.StringExact("test-ws-a-" + suffix),
						"name":               knownvalue.StringExact("scim-group"),
					})),
					statecheck.ExpectKnownValue("data.meshstack_workspace_user_group.by_display_name_in_workspace", tfjsonpath.New("metadata"), knownvalue.ObjectExact(map[string]knownvalue.Check{
						"owned_by_workspace": knownvalue.StringExact("test-ws-b-" + suffix),
						"name":               knownvalue.StringExact("other-group"),
					})),
				},
			},
			{
				Config:      hclStep(t, "data-sources/workspace_user_group/lookup", 2, vars),
				ExpectError: regexp.MustCompile(`(?s)Workspace user group is ambiguous.*(scim-group.*other-group|other-group.*scim-group)`),
			},
			{
				Config:      hclStep(t, "data-sources/workspace_user_group/lookup", 3, vars),
				ExpectError: expectErrorWords("Workspace user group not found", "5f0c2a8e-7d1b-4c3a-9e6f-2b8d4a1c7e93"),
			},
		},
	})
}
