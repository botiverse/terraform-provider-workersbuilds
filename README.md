# Terraform provider for Cloudflare Workers Builds

Connect a Cloudflare Worker to a GitHub repository and manage the push trigger that builds and deploys it. A Terraform plan shows the branch, path filters, working directory, and commands that will change.

[Complete Terraform example](examples/trigger/main.tf) · [Trigger resource and import](docs/resources/trigger.md) · [Worker lookup](docs/data-sources/worker.md)

## Prerequisites

Install the Cloudflare GitHub App for the repository, create the Worker, and select a build token with the permissions its deployment requires. Set `CLOUDFLARE_API_TOKEN` in the Terraform runner to a **user-owned** token with **Workers Builds Configuration Edit** for the target account. Looking up a Worker by name also needs **Workers Scripts Read**. The build token UUID in the resource identifies a token saved in Cloudflare. The API bearer token stays in the runner environment.

Each Worker should have a single Terraform owner. Creating the first trigger upserts the shared GitHub connection, then creates a trigger on that Worker. If a trigger already exists, creation stops with an import instruction. This also lets an operator recover from a lost create response without guessing which trigger Terraform should own. A destroy removes the tracked trigger and leaves the Worker, shared GitHub connection, and deployed versions in place.

[Cloudflare Workers Builds API](https://developers.cloudflare.com/workers/ci-cd/builds/api-reference/)

## Develop

Install Go at the version specified in `go.mod` or later, and put Terraform on PATH. Run `go test ./...` and `go build .`. The lifecycle test runs Terraform against a local HTTP server through create, an empty second plan, update, import, drift correction and destroy. It uses synthetic data throughout.

## Package a release

The GoReleaser v2 configuration builds Linux, macOS and Windows zip archives on amd64 and arm64. To check the packaging locally, run `goreleaser release --snapshot --clean --skip=sign,publish`. For a registry release, check out the reviewed `vX.Y.Z` tag and run `goreleaser release --clean` with the release maintainer's GitHub access and GPG signing fingerprint. Register the signing public key and the provider repository with the Terraform Registry to make the version available to `terraform init`.
