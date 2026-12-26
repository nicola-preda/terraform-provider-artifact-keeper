# terraform-provider-artifact-keeper

Manage **Artifact Keeper** as code, through its REST API. The goal is the whole
configurable surface: every whole-object endpoint the API exposes, and every setting you
can change in the UI, is a Terraform resource.

Attribute names match the API's JSON fields one-to-one (`repo_type`, `is_public`, …), so
there's nothing to translate in your head.

Requires Terraform 1.5.7+ or OpenTofu. Tracks Artifact Keeper **1.13.4** (see
[MAINTAINING.md](MAINTAINING.md) for the coverage map and per-release upgrade checks).

## What you can manage

69 resources and 15 data sources. Each row is a job you'd otherwise do by clicking through
the admin UI; [`docs/`](docs/) has the full schema for every resource.

| What you want to do | Resources |
|---|---|
| Create hosted, proxy and virtual repositories, and set quotas, anonymous access, versioning, project ownership, MCP registry policy | `repository`, `repository_virtual_member` |
| Tune a repository's proxy behaviour: cache TTL and size cap, cache-only mode, stale serving and upstream deletes, upstream credentials, egress proxy, path rewrites, npm scope limits, PyPI tracks | `repository_cache_ttl`, `repository_proxy_cache_cap`, `repository_upstream_mode`, `repository_stale_if_error_grace`, `repository_on_upstream_not_found`, `repository_upstream_auth`, `repository_egress_proxy`, `repository_routing_rules`, `repository_upstream_filter`, `repository_npm_scope_policy`, `repository_pypi_track` |
| Gate what enters a repository: vulnerability scanning, age-based holds on fresh upstream releases, curation rules | `repository_security`, `repository_uncataloged_policy`, `age_gate`, `curation_rule`, `repository_allowlist` |
| Expire and clean up artifacts on a schedule | `lifecycle_policy`, `lifecycle_policy_assignment` |
| Promote artifacts between staging and release repositories, with rules and quality bars | `promotion_rule`, `repository_release_target`, `quality_gate`, `security_policy`, `license_policy` |
| Sign metadata and artifacts, rotate and revoke the signing keys, hand their public keys to client keyrings | `signing_key`, `repository_signing_config`, `data.artifactkeeper_signing_key_public`, `data.artifactkeeper_repository_signing_public_key` |
| Onboard teams: projects, groups, users, per-repository permissions | `project`, `project_membership`, `group`, `group_membership`, `user`, `user_role_assignment`, `permission` |
| Issue credentials for CI: service accounts, scoped tokens, per-repo tokens, keyless OIDC from your CI provider | `service_account`, `service_account_token`, `api_token`, `user_api_token`, `repo_token`, `ci_oidc_provider`, `ci_oidc_identity_mapping` |
| Wire up SSO against your IdP, require 2FA of local accounts, and bound how long a minted API token lives | `sso_oidc`, `sso_oidc_group`, `sso_saml`, `sso_ldap`, `totp_policy`, `token_policy` |
| Replicate between instances and target peers by label | `peer`, `peer_repository_subscription`, `peer_instance_label`, `peer_network_profile`, `sync_policy`, `remote_instance` |
| Import from a legacy registry (Nexus, Artifactory) | `migration_source`, `migration_job` |
| Prove ownership of an MCP namespace's domain and verify it once the record is published | `mcp_namespace_proof`, `mcp_namespace_proof_verification` |
| Approve pinned versions of MCP servers from a Remote MCP registry's catalog | `repository_mcp_pin` |
| Notify on events, rotate a webhook's signing secret in place | `webhook`, `email_subscription` |
| Set instance-wide behaviour: retention, upload limits, anonymous downloads, telemetry, which package formats are enabled, plugins installed from git or a zip | `system_settings`, `runtime_settings`, `telemetry_settings`, `format_handler`, `plugin` |
| Announce maintenance windows in the UI and on API responses | `system_banner` |
| Look up objects you don't manage here, by their natural key | `data.artifactkeeper_repository`, `data.artifactkeeper_project`, `data.artifactkeeper_user`, `data.artifactkeeper_group`, `data.artifactkeeper_service_account`, `data.artifactkeeper_peer`, `data.artifactkeeper_sso_oidc`, `data.artifactkeeper_sso_ldap`, `data.artifactkeeper_sso_saml` |
| Read what the instance offers and export its configuration: feature flags, storage backends, the webhook signing keys, the config-as-code export | `data.artifactkeeper_system_config`, `data.artifactkeeper_storage_backends`, `data.artifactkeeper_webhook_jwks`, `data.artifactkeeper_config_export` |

Deliberately **not** modelled, because they aren't declarative state: imperative actions
(approvals, promotion and migration runs, quarantine release, plugin reloads, cache
invalidation, storage GC, backup runs), read-only and monitoring endpoints, the package
wire protocols themselves, and SMTP (env-configured upstream, with only a test endpoint).
[MAINTAINING.md](MAINTAINING.md#capability-gaps-backend-offers-provider-doesnt-model) has
the exact boundary.

## Usage

```hcl
terraform {
  required_providers {
    artifactkeeper = {
      source  = "nicola-preda/artifact-keeper"
      version = "~> 1.13.4"
    }
  }
}

provider "artifactkeeper" {
  endpoint = "https://artifact-keeper.example.com" # or ARTIFACT_KEEPER_ENDPOINT
  token    = var.token                             # or ARTIFACT_KEEPER_TOKEN
}

# A pull-through cache of the public npm registry.
resource "artifactkeeper_repository" "npm_proxy" {
  key          = "npm-remote"
  name         = "npm (proxy)"
  format       = "npm"
  repo_type    = "remote"
  upstream_url = "https://registry.npmjs.org"
  is_public    = true
}
```

**Auth:** a bearer `token` (an Artifact Keeper API token), or `username` + `password`
(traded for a token at `POST /api/v1/auth/login`). Any of these can come from the
environment: `ARTIFACT_KEEPER_TOKEN`, `ARTIFACT_KEEPER_USERNAME`, `ARTIFACT_KEEPER_PASSWORD`.

Use an unrestricted admin token: an admin user's token with the `*` or `admin` scope and no repository restriction (`repo_selector`, `repository_ids`). Artifact Keeper holds a token to its scopes and repositories on every route, so a restricted token is refused admin calls such as group management or webhook secret rotation.

## Gotchas

- **Destroying a `repository`, `user`, or `group` is irreversible.** Deleting a repository
  takes every artifact with it; guard the important ones with
  `lifecycle { prevent_destroy = true }`.
- **Secrets are stored in state.** Credential fields are marked sensitive (masked in output) but still written to state. Caller-supplied secrets also have a write-only `<attr>_wo` alternative that never reaches plan or state, with `<attr>_wo_version` to send a new value: `repository_upstream_auth.password`, `repository_egress_proxy.proxy_url`, `sso_oidc.client_secret`, `sso_ldap.bind_password`, `user.password`, `webhook.secret`, `peer.api_key`, `remote_instance.api_key`, `migration_source.credential_token` and `credential_password`. These need Terraform 1.11+ or OpenTofu 1.11+, the plain attributes keep working on older clients down to the 1.5.7 floor. Otherwise use an encrypted backend, or OpenTofu's native state encryption.
- **Peers show `offline`** until the backend receives heartbeats. The upstream emitter
  isn't in place yet, so that status is expected.

## Dev and non-TLS instances

```hcl
# self-signed HTTPS: skip cert verification (insecure; dev / trusted networks only)
provider "artifactkeeper" {
  endpoint             = "https://artifact-keeper.dev.internal"
  insecure_skip_verify = true # or ARTIFACT_KEEPER_INSECURE_SKIP_VERIFY
}

# no TLS: a plain http:// endpoint (a bare host with no scheme defaults to https)
provider "artifactkeeper" {
  endpoint = "http://localhost:8080"
}
```

## Versioning

The provider version tracks the Artifact Keeper version it's validated against, and every
release's acceptance suite is run against that exact backend image. The patch digit is the
provider's own, so it can run ahead: `v1.13.4` is the current release and targets Artifact
Keeper 1.13.4. Pin with `~> 1.13.4`.

`1.8.0` and `1.8.1` were published and withdrawn; neither installs. See the changelog.

## Development

```sh
go build ./...
go test ./...   # unit tests; acceptance tests need a live instance (see MAINTAINING.md)
```

Point Terraform at a local build with `dev_overrides` in `~/.terraformrc`:

```hcl
provider_installation {
  dev_overrides { "nicola-preda/artifact-keeper" = "/path/to/GOBIN" }
  direct {}
}
```
