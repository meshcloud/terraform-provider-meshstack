resource "meshstack_workspace" "test" {
  metadata = {
    name = "test-ws-[[.suffix]]"
  }
  spec = {
    display_name = "Test Workspace"
  }
}

data "meshstack_workspace" "example" {
  metadata = {
    name = meshstack_workspace.test.metadata.name
  }
}

resource "meshstack_project" "test" {
  metadata = {
    name               = "test-proj-[[.suffix]]"
    owned_by_workspace = meshstack_workspace.test.metadata.name
  }
  spec = {
    display_name = "Test Project"
  }
}

resource "meshstack_platform_type" "test" {
  metadata = {
    name               = upper("test-pt-[[.suffix]]")
    owned_by_workspace = meshstack_workspace.test.metadata.name
  }
  spec = {
    display_name     = "Test Platform Type [[.suffix]]"
    default_endpoint = "https://platform.example.com"
    icon             = "data:image/svg+xml;base64,PHN2ZyB4bWxucz0iaHR0cDovL3d3dy53My5vcmcvMjAwMC9zdmciLz4="
  }
}

resource "meshstack_platform" "test" {
  metadata = {
    name               = "test-platform-[[.suffix]]"
    owned_by_workspace = meshstack_workspace.test.metadata.name
  }
  spec = {
    display_name      = "Test Platform"
    description       = "Custom platform using a meshPlatformType"
    endpoint          = "https://custom-platform.example.com"
    documentation_url = "https://docs.example.com"
    location_ref      = { name = "global" }
    availability = {
      restriction              = "PUBLIC"
      publication_state        = "PUBLISHED"
      restricted_to_workspaces = []
    }
    quota_definitions = []
    config = {
      custom = {
        platform_type_ref = meshstack_platform_type.test.ref
      }
    }
    contributing_workspaces = []
  }
}

resource "meshstack_building_block_definition" "platform_tenant_id" {
  metadata = {
    owned_by_workspace = meshstack_workspace.test.metadata.name
  }
  spec = {
    display_name        = "Platform Tenant ID Provider"
    description         = "Provides a platform tenant ID for custom platform tenants"
    target_type         = "TENANT_LEVEL"
    supported_platforms = [{ name = meshstack_platform_type.test.metadata.name }]
  }
  version_spec = {
    draft = false
    inputs = {
      tenant_id = {
        display_name    = "Tenant ID"
        type            = "STRING"
        assignment_type = "STATIC"
        argument        = jsonencode("test-tenant-id")
      }
    }
    implementation = {
      manual = {}
    }
    outputs = {
      tenant_id = {
        display_name    = "Tenant ID"
        assignment_type = "PLATFORM_TENANT_ID"
      }
    }
  }
}

resource "meshstack_landingzone" "test" {
  metadata = {
    name               = "test-lz-[[.suffix]]"
    owned_by_workspace = meshstack_workspace.test.metadata.name
  }
  spec = {
    display_name                  = "Test Landing Zone"
    description                   = "A custom landing zone"
    automate_deletion_approval    = false
    automate_deletion_replication = false
    platform_ref                  = meshstack_platform.test.ref
    platform_properties = {
      custom = {}
    }
    mandatory_building_block_refs = [meshstack_building_block_definition.platform_tenant_id.ref]
  }
}

resource "meshstack_tenant" "test" {
  metadata = {
    owned_by_workspace = meshstack_project.test.metadata.owned_by_workspace
    owned_by_project   = meshstack_project.test.metadata.name
  }
  spec = {
    platform_ref     = meshstack_platform.test.ref
    landing_zone_ref = meshstack_landingzone.test.ref
  }
  wait_for_completion = true

  timeouts = {
    create = "5m"
    delete = "5m"
  }
}

resource "meshstack_building_block_definition" "example_tenant" {
  metadata = {
    owned_by_workspace = data.meshstack_workspace.example.metadata.name
  }

  spec = {
    display_name        = "Test BB v3 Tenant Definition"
    description         = "A tenant-level building block definition for BB v3 resource tests"
    target_type         = "TENANT_LEVEL"
    supported_platforms = [{ name = meshstack_platform_type.test.metadata.name }]
  }

  version_spec = {
    draft = false

    inputs = {
      name = {
        display_name           = "Name"
        description            = "Name of the resource"
        type                   = "STRING"
        assignment_type        = "USER_INPUT"
        updateable_by_consumer = true
      }
      size = {
        display_name           = "Size"
        description            = "Size of the resource"
        type                   = "INTEGER"
        assignment_type        = "USER_INPUT"
        updateable_by_consumer = true
      }
      environment = {
        display_name           = "Environment"
        description            = "Target environment"
        type                   = "SINGLE_SELECT"
        assignment_type        = "USER_INPUT"
        updateable_by_consumer = true
        selectable_values      = ["dev", "staging", "prod"]
      }
      # STRING-typed sensitive USER_INPUT: the consumer supplies it and the backend surfaces only its
      # sha256 hash in all_inputs. Passed to the terraform module below as a sensitive variable.
      api_key = {
        display_name           = "API Key"
        description            = "A sensitive API key handed to the terraform implementation"
        type                   = "STRING"
        assignment_type        = "USER_INPUT"
        updateable_by_consumer = true
        sensitive              = {}
      }
    }

    implementation = {
      terraform = {
        terraform_version = "1.9.0"
        repository_url    = "[[.repository_url]]"
      }
    }

    outputs = {
      # The terraform module echoes the decrypted api_key back as this non-sensitive output. The
      # acceptance test asserts it equals the supplied secret, proving the runner decrypted the
      # sensitive input end to end.
      api_key_echo = {
        display_name    = "API Key Echo"
        type            = "STRING"
        assignment_type = "NONE"
      }
    }
  }
}

data "meshstack_tenants" "example" {
  owned_by_workspace = meshstack_tenant.test.metadata.owned_by_workspace
  project            = meshstack_tenant.test.metadata.owned_by_project
}

data "meshstack_building_block_definition" "example" {
  metadata = {
    uuid = meshstack_building_block_definition.example_tenant.metadata.uuid
  }
}

[[ example "resources/meshstack_building_block/resource_02_tenant.tf" ]]
[[ if .output_function_example ]]
[[ example "functions/building_block_output/function.tf" ]]
[[ end ]]
