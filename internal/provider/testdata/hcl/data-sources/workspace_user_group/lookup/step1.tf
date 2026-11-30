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

data "meshstack_workspace_user_group" "by_egid" {
  spec = {
    egid = meshstack_workspace_user_group.scim.spec.egid
  }
}

data "meshstack_workspace_user_group" "by_display_name_in_workspace" {
  metadata = {
    owned_by_workspace = meshstack_workspace.second.metadata.name
  }
  spec = {
    display_name = upper(meshstack_workspace_user_group.same_display_name.spec.display_name)
  }
}
