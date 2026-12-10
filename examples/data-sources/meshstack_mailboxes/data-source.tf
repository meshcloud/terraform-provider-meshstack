data "meshstack_mailboxes" "security" {
  # optional filtering
  topic = ["SECURITY_ADVISORIES_AND_BREAKING_CHANGES"]
  # email = "security@example.com"
}
