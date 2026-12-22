# Developing the meshStack Terraform Provider

Contributor guide: how to build, run, test, and extend the provider. For the always-on rules and
the agentic-coding loop see [`AGENTS.md`](AGENTS.md); this file is the detailed how-to it points at.
End users consuming the released provider want the [`README.md`](README.md) instead.

## Prerequisites

- **Go 1.27+** (`go.mod` targets `go 1.27`).
- **[Task](https://taskfile.dev)** — the task runner for every workflow below (`Taskfile.yml`).
- **[OpenTofu](https://opentofu.org)** — `task generate` and the tests run `tofu`. The test tasks
  point the tests at it through `TF_ACC_TERRAFORM_PATH` and `TF_ACC_PROVIDER_HOST`, and so does the
  nix dev shell; a `go test` without `task` outside that shell needs both set by hand.
- A meshStack with **API credentials** for anything that talks to a backend (tests, manual runs) —
  see [Backends & authentication](#backends--authentication).

Or skip installing these: `flake.nix` provides a complete dev shell with every tool pinned (Go,
Task, OpenTofu, …). Run `nix develop` to enter it, or
`nix develop --command task testacc` for a one-off. golangci-lint is not in that list on purpose —
it is a `tool` directive in `go.mod`, so `task lint` builds it from source with the pinned Go and
needs no dev shell at all.

## Build & install

```bash
task build     # compile ./terraform-provider-meshstack
task install   # go install into $GOBIN (for dev_overrides, below)
task clean      # remove build artifacts
```

### Run a dev build from OpenTofu (`dev_overrides`)

To exercise the just-built provider from your own `.tf` configs (rather than the released registry
version), point OpenTofu at your `$GOBIN` in `~/.terraformrc`:

```hcl
provider_installation {
  dev_overrides {
    "meshcloud/meshstack"                       = "<GOBIN>"
    "registry.terraform.io/meshcloud/meshstack" = "<GOBIN>"
  }
  # Everything else still resolves from its normal registry.
  direct {}
}
```

Replace `<GOBIN>` with `go env GOBIN` (or `go env GOPATH` + `/bin`). Run `task install` after each
change. With a dev override OpenTofu prints a warning and **skips `tofu init`** — run
`plan`/`apply` directly. For a scoped, git-ignored playground that keeps this override out of your
global `~/.terraformrc`, see "Run a config against a dev build" in the
**`terraform-provider-meshstack`** skill — note it wires up a *different* target
(the repo-root binary via `task build`, through a scoped `TF_CLI_CONFIG_FILE`), so don't mix the two:
this global setup points at `$GOBIN` and rebuilds with `task install`.

### Run the snapshot of `main` from OpenTofu

To run the provider built from `main` without building it yourself, copy the binary out of the
[snapshot image](#docs-release-notes--ci) and point a scoped `dev_overrides` at it:

```bash
dir=$HOME/.cache/meshstack-provider-snapshot
mkdir -p "$dir"
docker pull ghcr.io/meshcloud/terraform-provider-meshstack:main
container=$(docker create ghcr.io/meshcloud/terraform-provider-meshstack:main)
docker cp "$container:/terraform-provider-meshstack" "$dir/"
docker rm "$container"
cat > "$dir/tofu.rc" <<EOF
provider_installation {
  dev_overrides {
    "meshcloud/meshstack"                       = "$dir"
    "registry.terraform.io/meshcloud/meshstack" = "$dir"
  }
  direct {}
}
EOF
export TF_CLI_CONFIG_FILE=$dir/tofu.rc
```

Every `tofu` call in this shell then runs the snapshot, and every plan and apply shows its version in
a warning. If you run `tofu init`, it still resolves the `meshcloud/meshstack` version constraint of
the config against the registry, so a constraint that no release satisfies fails.

## Backends & authentication

The provider authenticates with a meshStack **API key** (`MESHSTACK_API_KEY` = key UUID,
`MESHSTACK_API_SECRET` = its secret) against `MESHSTACK_ENDPOINT`. Bootstrapping these is manual
today:

- **Bring your own meshStack** (default): create an API key in the meshStack you administer and set
  `MESHSTACK_ENDPOINT` / `MESHSTACK_API_KEY` / `MESHSTACK_API_SECRET`. A `.env` in the repo root is
  the convention (it is git-ignored); `set -a && source .env && set +a` exports it to child
  processes (plain `source` does not).
- **meshcloud-internal — local dev stack**: the `.env` for a local backend is reconstructible from
  the `meshfed-release` dev seed; the **`acceptance-testing`** skill documents the exact values.

Resolution goes through `github.com/meshcloud/meshstack-cli/pkg/auth`, which the provider and the
meshStack CLI share, so both apply the same order: the `provider` block, then the environment, then
a **meshStack CLI profile**. The acceptance suite deliberately uses the environment — it resolves
from an empty provider block, so a run touches no profile and writes no file.

A profile is the other way to run a scratch config: `meshstack login` writes one, and the
`profile` argument or `MESHSTACK_PROFILE` names it, so the configuration needs no credential at
all. A profile holding a browser login acts in exactly one workspace, because meshStack binds a
user access token to one; the `workspace` argument or `MESHSTACK_WORKSPACE` names it, and without
either the provider takes the profile's default, which `meshstack login` stores. Both
tools take the same lock while renewing, which is why the provider writes a rotated refresh token
back rather than leaving a stale one behind.

> Acceptance tests are **state-independent by design**: each run creates its own resources
> (workspaces and the like) with random-suffixed names, so concurrent runs and pre-existing data
> never collide or interfere. A test-harness guard (`provider_test.go`, `requireLocalMeshStack`)
> nonetheless pins them to `http://localhost` — not because they harm other data, but as a *cleanup*
> safety net: teardown can still fail, and a throwaway local backend can be wiped and rebuilt clean,
> whereas a shared meshStack can't. Manual/scratch runs are not guarded and may target any
> dev/sandbox meshStack you own, but **never production**.
>
> Persistent-instance coverage is complementary and lives elsewhere: the *meshcloud-internal*
> `../meshstack-smoke-tests` run against a real, persistent `meshstack-dev` — always exercising the
> provider from this repo's `main`/trunk (not a released version), to catch provider bugs before a
> release.

## Testing

All tests call `ApplyAndTest`, which auto-selects its mode:

| Mode | Trigger | Backend | Command |
|---|---|---|---|
| **Unit** | `TF_ACC` unset | in-memory mock client | `task test` |
| **Acceptance** | `TF_ACC=1` | real local meshStack | `task testacc` |

```bash
task test                          # unit (mock) tests
task test -- -run=TestValidation   # filter by name
task testacc                       # acceptance tests (needs a local backend + .env)
task testacc -- -run=BuildingBlock # filter by name
```

- Keep the two modes in **lock-step**: a step or assertion that *can* run in both *should*. Gate on
  `IsMockClientTest()` only for what the mock genuinely can't reproduce, and always say why.
- Running and debugging the acceptance suite (backend bring-up, log correlation, common failures)
  is the **`acceptance-testing`** skill.
- Reproducing a bug or a single failing test as a standalone config — or scaffolding a demo /
  working starting point — is "Run a config against a dev build" in the
  **`terraform-provider-meshstack`** skill.

### Building against sibling meshcloud modules (*meshcloud-internal*)

This repo builds against the versions its `go.mod` pins, and that is what its own CI tests. To build
against another meshcloud Go module's working tree instead — `meshstack-cli`, whose `client` package
this provider imports, above all — check the repositories out beside `meshfed-release` as `../<repo>`
and run `./gradlew goWork` there. That writes a single `go.work` in the **parent** directory, with a
`use ./<repo>` line per repository it finds; nothing lands inside this one. Go searches upwards for
it, so `task test`, `task build` and a plain `go test` here then resolve `github.com/meshcloud/…`
imports to the sibling sources. `GOWORK=off` in front of a command gets the pinned versions back for
that one run. `meshfed-release` also runs this repo's acceptance suite against a backend it builds:
`./gradlew :terraform-provider-meshstack:acceptanceTest`.

Because the `go.work` hides the `go.mod` pin, a pull request here can pass its acceptance run with a
pin to a `meshstack-cli` commit that never reaches `meshstack-cli`'s `main`. GitHub rewrites the
commits of a merged pull request, even one it could fast-forward. The `meshstack-cli Pin` check
therefore builds a pull request against the `meshstack-cli` branch of the same name, and requires
that the pin compiles the same `meshstack-cli` sources. A change to a package this provider does not
compile needs no repin. Without such a branch, it requires the pinned commit to be on
`meshstack-cli`'s `main`. `task cli:pin` runs the same check against your own `go.work`, and names
the command that repins.

### Adding a resource / data source (and its tests)

Adding or reworking a resource or data source — the implementation, example `.tf` files, the
HCL step files its test applies, and a good create→update→import `TestAcc` test — is the
**`resource-development`** skill. It also owns the schema/client design conventions (meshObject
refs, DTOs, `Id`/`Uuid` naming, receivers, preview API, computed-only outputs). In short:

1. `internal/provider/<name>_resource.go` — CRUD + `Schema`.
2. `github.com/meshcloud/meshstack-cli/client` — typed API client methods, in the
   [meshstack-cli](https://github.com/meshcloud/meshstack-cli) repository.
3. `provider.go` — register it.
4. `examples/resources/meshstack_<name>/` — example `.tf`.
5. `internal/provider/testdata/hcl/resources/<name>/step<N>.tf` — one HCL file per test step.
6. `task generate` — regenerate `docs/`.
7. Write the release note entry into the pull request description (the **`release-notes`** skill).

## Lint & formatting

Lint runs **only** via `task lint` (golangci-lint v2, config in `.golangci.yml`), which also
enforces formatting — gci import ordering (stdlib → third-party → local, blank-line separated) and
gofmt. `govet` is a configured linter, so do **not** run `go vet` separately.

```bash
task lint            # golangci-lint (includes format check)
task lint -- --fix   # auto-fix formatting and fixable lint issues
```

`task lint` runs `go tool golangci-lint`, so the version is the one pinned in `go.mod` and nothing
has to be installed first. Do not call a `golangci-lint` on your PATH instead: its formatters use
the `go/format` compiled into the binary, so a linter built by a different Go release enforces
different formatting than CI does, and one built by an older Go refuses to run at all.

`task lint` also runs the `go fix` modernizers, as the linter `modernize`. See the **`modern-go`** skill.

## Docs, release notes & CI

- **Registry docs** are generated — run `task generate` after schema changes and commit `docs/`.
- **Release notes**: the repository has no changelog file. When a `vX.Y.Z` tag is pushed, the
  `Release` workflow runs `tools/releaser`, which builds the GitHub release notes from the commits
  on `main` since the previous tag. Every `feat` commit, every `fix` commit and every commit with
  `!` gets an entry, and the text of the entry is a leading blockquote in the pull request
  description. Preview the notes and the next version with

  ```bash
  GOWORK=off go run ./tools/releaser "$(git describe --tags --abbrev=0 --match 'v*' HEAD^)..HEAD"
  ```

  The notes go to stdout, the warnings and the next version go to stderr. The releaser needs a token
  in `GITHUB_TOKEN` or `GH_TOKEN`, for example from `export GH_TOKEN=$(gh auth token)`. The
  `Release notes` workflow shows the same on every push to `main`. The **`release-notes`**
  skill describes how to write an entry, how to link an issue that the change closes and how to pick
  the version.
- **Release signing**: the `Release` workflow runs in the `release` environment (only `v*` tags,
  see `infra/github`), which holds `GPG_PRIVATE_KEY` and `PASSPHRASE`. GoReleaser creates a draft
  release and signs the `SHA256SUMS` file. The workflow then checks the signature against
  `.github/release-signing-key.asc`, attests the files and publishes the draft. The key does not
  expire. When it is replaced, update that file in the same change, add the key on the Terraform
  Registry, and submit it to the OpenTofu registry with the provider key form of
  `opentofu/registry`.
  The daily `Verify Release` workflow runs `task verify-release` for the latest release.
- **Snapshot image of `main`**: the `Build snapshot image` workflow builds every push to `main`
  with `goreleaser build --snapshot` for linux/amd64 and linux/arm64 and pushes the binary as
  `ghcr.io/meshcloud/terraform-provider-meshstack:main`, with the binary at
  `/terraform-provider-meshstack`. The image of the meshStack building block runner copies it into
  its `dev_overrides`, and the meshStack smoke tests use it the same way. The binary is unsigned, its
  version is `<next patch>+dev.<short commit>`, and the label `org.opencontainers.image.revision`
  names the commit.
- **Commits** follow Conventional Commits (`feat:`, `fix:`, `docs:`, `chore:`, `feat!:` for
  breaking). Pull requests are rebase-merged, so `main` has a linear history and every commit title
  lands on it. A ruleset on `main` accepts only commit titles that match

  ```text
  ^(feat|fix|docs|test|ci|chore|refactor|build|perf|revert)(\([^)]+\))?!?: .+
  ```
- **CI/CD**: GitHub Actions, every action pinned to a full 40-char SHA — for a new action resolve the
  latest release (`gh api repos/<o>/<r>/releases/latest --jq .tag_name`, then
  `gh api repos/<o>/<r>/git/refs/tags/<tag> --jq .object.sha`) rather than copying a SHA out of an
  example. Everything that runs here — build, lint, docs generation, unit tests — needs no backend
  and no credentials; the acceptance suite runs in the *meshcloud-internal* `meshfed-release` and
  reports back as the merge-gating `Acceptance Tests (meshStack backend)` check. See the
  **`acceptance-testing`** skill.
- **Coverage**: the unit half is published here as the `covdata-unit` artifact, and that same
  `meshfed-release` run merges it with the acceptance half into one pull request comment. A pull
  request with no acceptance run gets only the unit figure, in the `Go Test` job's run summary.

## Skills index

The on-demand procedures under `.agents/skills/` are indexed in **[`AGENTS.md`](AGENTS.md) →
"Where things live"** — the single canonical list, referenced from there rather than duplicated
here.
