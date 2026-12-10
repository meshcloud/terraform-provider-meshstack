resource "meshstack_mailbox" "example" {
  spec = {
    email  = "billing@example.com"
    topics = ["FINOPS_AND_BILLING"]
  }
}
