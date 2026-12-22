resource "meshstack_tag_definition" "rejected" {
  spec = {
    target_kind  = "meshProject"
    key          = "test-rejected-[[.suffix]]"
    display_name = "Test Rejected"
    value_type = {
      multi_select = {
        options       = ["a", "b"]
        default_value = ["a", "c"]
      }
    }
  }
}
