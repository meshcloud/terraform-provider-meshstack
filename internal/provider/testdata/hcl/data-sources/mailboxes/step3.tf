resource "meshstack_mailbox" "test" {
  spec = {
    email  = "security-[[.suffix]]@example.com"
    topics = ["SECURITY_ADVISORIES_AND_BREAKING_CHANGES"]
  }
}

[[ example "data-sources/meshstack_mailboxes/data-source.tf" ]]

data "meshstack_mailboxes" "by_email" {
  email = meshstack_mailbox.test.spec.email
}
