terraform {
  required_providers {
    workersbuilds = {
      source  = "botiverse/workersbuilds"
      version = "= 0.1.0"
    }
  }
}

variable "account_id" { type = string }
variable "build_token_uuid" { type = string }

data "workersbuilds_worker" "example" {
  account_id = var.account_id
  name       = "example-staging"
}

resource "workersbuilds_trigger" "example" {
  account_id            = var.account_id
  worker_tag            = data.workersbuilds_worker.example.tag
  provider_account_id   = "12345"
  provider_account_name = "example-org"
  repo_id               = "67890"
  repo_name             = "example-app"
  trigger_name          = "Staging pushes"
  branch_includes       = ["staging"]
  path_includes         = ["workers/example/**", "package-lock.json"]
  root_directory        = "workers/example"
  build_command         = "npm ci"
  deploy_command        = "npx wrangler deploy"
  build_token_uuid      = var.build_token_uuid
}
