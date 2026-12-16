output "api_key_echo" {
  value = provider::meshstack::building_block_output(meshstack_building_block.example_tenant.status, "api_key_echo")
}

# The fallback applies only while the building block has not succeeded, for example so that a destroy
# still plans after its run failed before it wrote this output.
output "api_key_echo_or_null" {
  value = provider::meshstack::building_block_output(meshstack_building_block.example_tenant.status, "api_key_echo", null)
}
