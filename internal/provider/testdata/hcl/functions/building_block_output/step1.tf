locals {
  status = {
    succeeded     = true
    action        = "NO_ACTION"
    health_status = "SUCCEEDED"
    outputs = tomap({
      name   = { value = jsonencode("my-name"), value_type = "STRING", assignment_type = "NONE" }
      size   = { value = jsonencode(16), value_type = "INTEGER", assignment_type = "NONE" }
      zones  = { value = jsonencode(["a", "b"]), value_type = "LIST", assignment_type = "NONE" }
      script = { value = jsonencode("echo hello"), value_type = "CODE", assignment_type = "NONE" }
      config = { value = jsonencode(jsonencode({ region = "eu", replicas = 3, tags = ["x"], extra = null })), value_type = "CODE", assignment_type = "NONE" }
    })
  }
}

output "name" {
  value = provider::meshstack::building_block_output(local.status, "name")
}

output "size" {
  value = provider::meshstack::building_block_output(local.status, "size")
}

output "zones" {
  value = provider::meshstack::building_block_output(local.status, "zones")
}

output "script" {
  value = provider::meshstack::building_block_output(local.status, "script")
}

output "config" {
  value = provider::meshstack::building_block_output(local.status, "config")
}

output "config_region" {
  value = provider::meshstack::building_block_output(local.status, "config").region
}

output "name_with_null_fallback" {
  value = provider::meshstack::building_block_output(local.status, "name", null)
}
