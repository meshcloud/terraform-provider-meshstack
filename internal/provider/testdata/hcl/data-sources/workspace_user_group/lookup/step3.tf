resource "meshstack_workspace" "first" {
  metadata = {
    name = "test-ws-a-[[.suffix]]"
  }
  spec = {
    display_name = "Test Workspace A"
  }
}

resource "meshstack_workspace" "second" {
  metadata = {
    name = "test-ws-b-[[.suffix]]"
  }
  spec = {
    display_name = "Test Workspace B"
  }
}

resource "meshstack_workspace_user_group" "scim" {
  metadata = {
    name               = "scim-group"
    owned_by_workspace = meshstack_workspace.first.metadata.name
  }
  spec = {
    display_name = "Group [[.suffix]]"
    egid         = "egid-[[.suffix]]"
  }
}

resource "meshstack_workspace_user_group" "same_display_name" {
  metadata = {
    name               = "other-group"
    owned_by_workspace = meshstack_workspace.second.metadata.name
  }
  spec = {
    display_name = "Group [[.suffix]]"
  }
}

[[ example "data-sources/meshstack_workspace_user_group/data-source_egid.tf" ]]
