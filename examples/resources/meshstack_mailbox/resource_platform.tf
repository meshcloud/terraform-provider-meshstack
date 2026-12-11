resource "meshstack_mailbox" "example_platform" {
  spec = {
    email  = "platform-team@example.com"
    topics = ["NEW_TENANT", "REPLICATION_FAILED", "PLATFORM_OPERATIONS"]

    # A topic about platforms needs at least one platform ref.
    platform_refs = [
      # every platform of this platform type
      { name = meshstack_platform_type.example.metadata.name },
      # one individual platform
      meshstack_platform.example.ref,
    ]
  }
}
