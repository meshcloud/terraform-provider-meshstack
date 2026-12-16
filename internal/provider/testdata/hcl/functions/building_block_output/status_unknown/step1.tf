resource "terraform_data" "status" {
  input = {
    succeeded     = true
    action        = "NO_ACTION"
    health_status = "SUCCEEDED"
    outputs = tomap({
      name = { value = jsonencode("my-name"), value_type = "STRING", assignment_type = "NONE" }
    })
  }
}

output "name" {
  value = provider::meshstack::building_block_output(terraform_data.status.output, "name")
}

output "name_with_null_fallback" {
  value = provider::meshstack::building_block_output(terraform_data.status.output, "name", null)
}
