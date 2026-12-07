# Workers Builds provider

Use this provider to configure GitHub push triggers on Cloudflare Workers. Install the Cloudflare GitHub App for the source repository, create the Worker and obtain the UUID of its Cloudflare build token.

Set the Terraform runner's `CLOUDFLARE_API_TOKEN` environment variable to a user-owned API token with **Workers Builds Configuration Edit** for the target account. Add **Workers Scripts Read** when using the Worker lookup. A build token UUID identifies the separate credential used by Cloudflare when a matching commit is built and deployed.

The [trigger](resources/trigger.md) manages the connection and push settings. The [Worker data source](data-sources/worker.md) looks up the immutable tag by script name.
