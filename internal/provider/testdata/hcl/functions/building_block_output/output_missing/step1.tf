locals {
  status = {
    succeeded     = [[.succeeded]]
    action        = "[[.action]]"
    health_status = "[[.health_status]]"
    outputs = tomap({
      name = { value = jsonencode("my-name"), value_type = "STRING", assignment_type = "NONE" }
    })
  }
}

output "result" {
  value = provider::meshstack::building_block_output(local.status, "missing"[[.fallback]])
}
