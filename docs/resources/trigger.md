# workersbuilds_trigger

Manages a GitHub push trigger for a Cloudflare Worker. See the [complete example](../../examples/trigger/main.tf).

| Argument | Meaning |
| --- | --- |
| `account_id`, `worker_tag` | Cloudflare account ID and immutable Worker tag. Both are required. |
| `provider_account_name`, `provider_account_id` | GitHub owner login and numeric owner ID as a string. |
| `repo_name`, `repo_id` | GitHub repository name and numeric repository ID as a string. |
| `trigger_name` | Display name for the trigger. |
| `branch_includes` | Required set of branch patterns, e.g. `["staging"]`. |
| `branch_excludes`, `path_includes`, `path_excludes` | Optional sets of branch or file filters. Default empty. |
| `root_directory` | Directory relative to repository root. Defaults to `/`. |
| `build_command`, `deploy_command` | Build command (defaults to empty) and required deployment command. |
| `build_token_uuid` | UUID of the existing Cloudflare build token. |

Account, Worker and repository identity changes replace the trigger. Other changes update the trigger in place. Settings outside this schema, including build environment variables, are left alone during updates. Replacement creates a new trigger with new defaults, so review trigger-specific variables and deploy hooks before approving a replacement.

## Import

Use the Cloudflare account ID, Worker tag and exact trigger UUID. To list trigger UUIDs, use the Workers Builds endpoint `GET /accounts/{account_id}/builds/workers/{worker_tag}/triggers`.

```sh
terraform import workersbuilds_trigger.example ACCOUNT_ID/WORKER_TAG/TRIGGER_UUID
terraform plan
```

Match the resource arguments to the imported trigger and check the plan before applying.
