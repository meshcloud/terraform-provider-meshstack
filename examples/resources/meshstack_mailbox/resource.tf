resource "meshstack_mailbox" "example" {
  spec = {
    email  = "finops@example.com"
    topics = ["FINOPS_AND_BILLING", "PRODUCT_RELEASES_AND_UPDATES"]
  }
}
