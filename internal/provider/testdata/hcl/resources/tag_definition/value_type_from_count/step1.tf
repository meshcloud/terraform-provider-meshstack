locals {
  tag_definitions = [
    {
      key        = "test-count-string-[[.suffix]]"
      value_type = { string = {} }
    },
    {
      key        = "test-count-single-select-[[.suffix]]"
      value_type = { single_select = { options = ["a", "b"], default_value = "a" } }
    },
  ]
}

resource "meshstack_tag_definition" "from_count" {
  count = length(local.tag_definitions)

  spec = {
    target_kind  = "meshProject"
    key          = local.tag_definitions[count.index].key
    display_name = "Test Count ${count.index}"
    value_type   = local.tag_definitions[count.index].value_type
  }
}
