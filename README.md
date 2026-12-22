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

## Verifying a release

OpenTofu and Terraform check that the `SHA256SUMS` file of a release is signed with the meshcloud GPG
key that their registry lists. The public key is also in this repository at
[`.github/release-signing-key.asc`](.github/release-signing-key.asc) (fingerprint
`C148 E18C D7B8 7E63 3E18 3AED 1D7B FDC4 4256 047A`). Releases up to v0.29.3 are signed with the
previous key `658F D666 31E2 C54A EBA8 DD27 0E79 DCB6 FBCB 38D9`.

From the release after v0.29.3 on, the release workflow also creates a
[GitHub artifact attestation](https://docs.github.com/en/actions/security-for-github-actions/using-artifact-attestations)
for each zip, the `SHA256SUMS` file and its `.sig` signature. It proves that the
[release workflow](.github/workflows/release.yml) built and signed these files at the release tag.
Check a downloaded file with the [GitHub CLI](https://cli.github.com):

```sh
gh attestation verify terraform-provider-meshstack_<version>_SHA256SUMS.sig \
  --repo meshcloud/terraform-provider-meshstack \
  --signer-workflow meshcloud/terraform-provider-meshstack/.github/workflows/release.yml \
  --source-ref refs/tags/v<version>
```

`task verify-release VERSION=<version>` (or `go run ./tools/verify-release <version>`, see [`tools/verify-release`](tools/verify-release))
checks the whole chain, from the registry entry to the attestations. A daily workflow runs it for the
latest release.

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
