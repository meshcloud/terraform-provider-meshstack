# This module puts the repository's GitHub configuration under version control. It is deployed by
# hand, like the equivalent modules in meshstack-hub and meshfed-release, and it covers the
# default-branch rulesets, the Actions event policy and the release environment.
locals {
  github_repository_name = "terraform-provider-meshstack"

  required_checks = {
    "Go Build"                             = local.github_actions_app_id
    "Go Lint and Format Check"             = local.github_actions_app_id
    "Generate Terraform Provider Docs"     = local.github_actions_app_id
    "Go Test"                              = local.github_actions_app_id
    "meshstack-cli Pin"                    = local.github_actions_app_id
    "Acceptance Tests (meshStack backend)" = local.satellite_app_id
  }

  # The provider cannot resolve an app slug to an id. Read one off a commit that carries the check:
  #   gh api /repos/meshcloud/terraform-provider-meshstack/commits/<sha>/check-runs \
  #     --jq '.check_runs[] | {name, app_id: .app.id, app: .app.slug}'
  github_actions_app_id = 15368  # github-actions
  satellite_app_id      = 781479 # meshcloud-gh-actions, which meshfed-release reports with
}

# The ruleset was created by hand in the GitHub UI before this module existed.
import {
  id = "${local.github_repository_name}:11629786"
  to = github_repository_ruleset.protect_default_branch
}

resource "github_repository_ruleset" "protect_default_branch" {
  repository  = local.github_repository_name
  name        = "Protect default branch"
  target      = "branch"
  enforcement = "active"

  # Org admins keep a bypass as an emergency escape hatch, and so does the maintain role
  # (RepositoryRole 2) for the same reason.
  bypass_actors {
    actor_id    = 0 # org admin (role-based; GitHub stores 0)
    actor_type  = "OrganizationAdmin"
    bypass_mode = "always"
  }

  bypass_actors {
    actor_id    = 2
    actor_type  = "RepositoryRole"
    bypass_mode = "always"
  }

  conditions {
    ref_name {
      include = ["~DEFAULT_BRANCH"]
      exclude = []
    }
  }

  rules {
    commit_message_pattern {
      name     = "Conventional Commits title"
      operator = "regex"
      pattern  = "^(feat|fix|docs|test|ci|chore|refactor|build|perf|revert)(\\([^)]+\\))?!?: .+"
    }

    # The live rule also has require_extra_approval_for_unattributed_changes = true, which the
    # provider cannot express as of 6.13.0 - it is missing from the schema, so it appears in no plan.
    # GitHub kept the setting through the apply that imported this ruleset, so it survives a PUT that
    # omits it. Check it after any apply that changes this rule, and restore it if it ever vanishes:
    #   gh api repos/meshcloud/terraform-provider-meshstack/rulesets/11629786 \
    #     --jq '.rules[] | select(.type == "pull_request")'
    pull_request {
      required_approving_review_count   = 1
      required_review_thread_resolution = true
      allowed_merge_methods             = ["rebase"]
      dismiss_stale_reviews_on_push     = false
      require_code_owner_review         = false
      require_last_push_approval        = false
    }

    required_status_checks {
      # A pull request has to be up to date with the default branch before it can merge, so a
      # check result always describes the code that actually lands.
      strict_required_status_checks_policy = true

      dynamic "required_check" {
        for_each = local.required_checks
        content {
          context        = required_check.key
          integration_id = required_check.value
        }
      }
    }
  }
}

# A bypass actor skips every rule of a ruleset, so the rules that bind everyone have their own.
resource "github_repository_ruleset" "linear_default_branch" {
  repository  = local.github_repository_name
  name        = "Linear default branch"
  target      = "branch"
  enforcement = "active"

  conditions {
    ref_name {
      include = ["~DEFAULT_BRANCH"]
      exclude = []
    }
  }

  rules {
    deletion                = true
    non_fast_forward        = true
    required_linear_history = true
  }
}

resource "restapi_object" "acceptance_test_events" {
  path                    = "/repos/meshcloud/${local.github_repository_name}/actions/policies"
  ignore_server_additions = true
  data = jsonencode({
    name        = "Acceptance test dispatch"
    enforcement = "active"
    conditions = {
      workflow_path = {
        include = [".github/workflows/test-acceptance.yml"]
        exclude = []
      }
    }
    rules = [{
      type       = "restrict_action_events"
      parameters = { allowed_events = ["pull_request_target", "push"] }
    }]
  })
}

# The release job runs in this environment, so its signing secrets reach only runs for a v* tag.
resource "github_repository_environment" "release" {
  repository  = local.github_repository_name
  environment = "release"

  deployment_branch_policy {
    protected_branches     = false
    custom_branch_policies = true
  }
}

resource "github_repository_environment_deployment_policy" "release_tags" {
  repository  = local.github_repository_name
  environment = github_repository_environment.release.environment
  tag_pattern = "v*"
}
