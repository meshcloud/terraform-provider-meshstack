resource "meshstack_user" "example" {
  metadata = {
    name = "jane.doe@example.com"
  }
  spec = {
    email      = "jane.doe@example.com"
    first_name = "Jane"
    last_name  = "Doe"
  }
}
