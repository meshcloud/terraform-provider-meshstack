locals {
  # A STRING output, decoded to a string.
  bucket_name = provider::meshstack::building_block_output(meshstack_building_block.bucket.status, "bucket_name")

  # A CODE output, decoded to the object its code holds. The fallback keeps a destroy planning
  # after the building block failed before it wrote this output.
  bucket_config = provider::meshstack::building_block_output(meshstack_building_block.bucket.status, "config", {})
}
