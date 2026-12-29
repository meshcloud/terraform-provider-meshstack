resource "meshstack_workspace" "test" {
  metadata = {
    name = "test-ws-[[.suffix]]"
  }
  spec = {
    display_name = "Test Workspace"
  }
}

data "meshstack_platform_types" "active" {
  lifecycle_status = "ACTIVE"
}

data "meshstack_platform_types" "deactivated" {
  lifecycle_status = "DEACTIVATED"
}

output "listed_as_active" {
  value = data.meshstack_platform_types.active.platform_types == null ? false : contains([for platform_type in data.meshstack_platform_types.active.platform_types : platform_type.metadata.name], "TEST-PT-[[.upper_suffix]]")
}

output "listed_as_deactivated" {
  value = data.meshstack_platform_types.deactivated.platform_types == null ? false : contains([for platform_type in data.meshstack_platform_types.deactivated.platform_types : platform_type.metadata.name], "TEST-PT-[[.upper_suffix]]")
}
