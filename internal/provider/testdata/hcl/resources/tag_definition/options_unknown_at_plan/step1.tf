resource "terraform_data" "options" {
  input = ["a", "b"]
}

resource "meshstack_tag_definition" "options_unknown_at_plan" {
  spec = {
    target_kind  = "meshProject"
    key          = "test-options-unknown-[[.suffix]]"
    display_name = "Test Options Unknown At Plan"
    value_type = {
      single_select = {
        options       = terraform_data.options.output
        default_value = "a"
      }
    }
  }
}
