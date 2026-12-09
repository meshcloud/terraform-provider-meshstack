terraform {
  required_version = ">= 1.0"

  required_providers {
    github = {
      source  = "integrations/github"
      version = "~> 6.13"
    }
    restapi = {
      source  = "Mastercard/restapi"
      version = "~> 3.0"
    }
  }

  backend "gcs" {
    bucket = "meshcloud-tf-states"
    prefix = "terraform-provider-meshstack/infra/github"
  }
}

provider "github" {
  owner = "meshcloud"
}

# integrations/github has no resource for Actions policies yet. restapi reads its token from
# REST_API_BEARER, such as `export REST_API_BEARER=$(gh auth token)` with admin rights.
provider "restapi" {
  uri                  = "https://api.github.com"
  write_returns_object = true
  headers = {
    Accept                 = "application/vnd.github+json"
    "X-GitHub-Api-Version" = "2022-11-28"
  }
}
