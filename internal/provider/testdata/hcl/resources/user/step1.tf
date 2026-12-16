resource "meshstack_user" "example" {
  metadata = {
    name = "test-user-[[.suffix]]@example.com"
  }
  spec = {
    email      = "test-user-[[.suffix]]@example.com"
    first_name = "Test"
    last_name  = "User"
  }
}
