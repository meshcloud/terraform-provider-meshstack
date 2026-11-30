# meshStack Provider for OpenTofu

The official [OpenTofu](https://opentofu.org) provider for [meshStack](https://www.meshcloud.io)
by meshcloud. It lets you manage meshStack resources — workspaces, projects, building blocks, tenants,
and more — as code.

The provider is published on the OpenTofu Registry, with full documentation and examples:
**[search.opentofu.org/provider/meshcloud/meshstack](https://search.opentofu.org/provider/meshcloud/meshstack/latest)**.
The same provider and docs are also on the HashiCorp registry, which renders them with a better layout:
[registry.terraform.io/providers/meshcloud/meshstack](https://registry.terraform.io/providers/meshcloud/meshstack/latest/docs).

## Usage

Declare the provider and let OpenTofu pull the released version from the registry:

```hcl
terraform {
  required_providers {
    meshstack = {
      source = "meshcloud/meshstack"
    }
  }
}

provider "meshstack" {
  endpoint = "https://your.meshstack.example" # or MESHSTACK_ENDPOINT
  apikey   = "..."                            # or MESHSTACK_API_KEY
}
```

Export the API key's secret as `MESHSTACK_API_SECRET`: an `apisecret` in the provider block is
written to the state.

See the [registry documentation](https://search.opentofu.org/provider/meshcloud/meshstack/latest)
for the full list of resources, data sources, and example configurations.

## For AI agents

AI agents that work with meshStack start with the
[meshStack agent context](https://docs.meshcloud.io/agent-context/index.md). It explains which login to
use, the guardrails and every task. Agents that manage meshStack with this provider also get the
[`terraform-provider-meshstack` skill](skills/terraform-provider-meshstack/SKILL.md): link it from your
repository's agent instructions.

## Support, bugs, feature requests

- **Support questions**: email support@meshcloud.io. Questions filed as GitHub issues are handled on a
  best-effort basis.
- **Feature requests**: [feedback.meshcloud.io](https://feedback.meshcloud.io).

## Contributing / development

Building the provider from source, running tests, and adding resources are covered in
[`DEVELOPMENT.md`](DEVELOPMENT.md) (and the always-on conventions in [`AGENTS.md`](AGENTS.md)).
