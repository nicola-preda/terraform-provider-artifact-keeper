# Changelog

All notable changes to this provider are documented here. The format is based on
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/). The provider version tracks
the Artifact Keeper release it is validated against (`v1.10.2` = Artifact Keeper 1.10.2);
see [MAINTAINING.md](MAINTAINING.md#versioning--releasing).

## [Unreleased]

## [1.13.4] - 2026-12-26

Validated against Artifact Keeper 1.13.4, a security release with no route or request field change the provider uses. The new resources need 1.13.3 or later, the rest works from 1.12.0 on as before.

### Added

- **`artifactkeeper_repository_virtual_member`**: one member of a virtual repository with an optional `priority`, so members can come from several modules. Do not combine it with `members` on the same repository
- **`artifactkeeper_lifecycle_policy_assignment`**: assigns one repository to a lifecycle policy, so a repository's module can attach itself to a shared policy. Leave `repository_ids` unset on that policy
- **`artifactkeeper_repository_mcp_pin`**: approves one `name@version` of an MCP server a Remote MCP repository's catalog already lists, with an optional `reason`. Destroy reopens the pin for review (Artifact Keeper has no pin delete). A pin someone blocks or reopens is pinned again on the next apply, a pinned version whose upstream content changed stays in review with a warning
- **`artifactkeeper_mcp_namespace_proof_verification`**: verifies an `artifactkeeper_mcp_namespace_proof` once its challenge is published and fails the apply when Artifact Keeper cannot find it, with `retry_timeout` (default `2m`) for DNS propagation. Meant to `depends_on` the DNS or web resource that publishes the record. A proof that stops verifying drops out of state, so the next apply checks it again
- `secret_rotation_trigger` on `artifactkeeper_webhook`: changing it rotates a server-generated signing secret in place (`POST /webhooks/{id}/rotate-secret`) and stores the new one in `secret`. The webhook keeps its id and deliveries, the previous secret is still accepted for 24 hours, and a second rotation inside that window is refused with 409 (the apply fails, the trigger in state stays, the next apply after the window retries). Conflicts with `secret` and `secret_wo`, a caller-chosen secret cannot be rotated in place
- `rotation_trigger` on `artifactkeeper_signing_key`: changing it rotates the key in place instead of replacing it. The successor takes over the repository's signing config, a `gpg` predecessor keeps co-signing for the server's overlap window, `previous_key_ids` lists the predecessors and destroy deletes them too
- `revoked` on `artifactkeeper_signing_key`: revokes the key, which cannot be undone, so setting it back to `false` replaces the key
- **`data.artifactkeeper_signing_key_public`** and **`data.artifactkeeper_repository_signing_public_key`**: a key's public half by key UUID, or the active metadata signing key of a repository, for apt, rpm and apk client keyrings
- Data sources to reference objects managed elsewhere: **`data.artifactkeeper_service_account`** (by the name it was created with), **`data.artifactkeeper_peer`**, **`data.artifactkeeper_sso_oidc`**, **`data.artifactkeeper_sso_ldap`** and **`data.artifactkeeper_sso_saml`** (by name). Secrets are never read
- Instance data sources: **`data.artifactkeeper_system_config`** (upload limit, storage backend, sign-in methods, scanners, plus the whole document as JSON) and **`data.artifactkeeper_storage_backends`**, to check what an instance offers at plan time, **`data.artifactkeeper_webhook_jwks`** for receivers that verify asymmetric webhook signatures, and **`data.artifactkeeper_config_export`**, the config-as-code export as a read-only snapshot for drift reviews
- `source_zip` and `source_zip_hash` on `artifactkeeper_plugin`: install a plugin package from a local zip (`plugin.toml` plus `plugin.wasm`) instead of git. The provider hashes the file on every plan, a change of content reinstalls the plugin and moving the file does not. Set `source_zip_hash` (`filesha256(...)`) to plan without the file, the upload is checked against it

### Changed

- `source_git_url` on `artifactkeeper_plugin` is optional, exactly one of `source_git_url` and `source_zip` is required
- Provider docs: the `token` must be an unrestricted admin token, Artifact Keeper refuses admin calls through a token restricted by scope or repository
- Token resources document the 1.13.4 binding: a token minted through an API token expires no later than that token and is revoked with it, so revoking or replacing the provider's API token revokes the tokens it minted and the next plan recreates them. A provider that signs in with `username` and `password` mints unbound tokens
- `docker-compose.test.yml` sets a test `AK_WEBHOOK_SECRET_KEY`, which webhook secret rotation needs

### Fixed

- `artifactkeeper_sso_oidc` and `data.artifactkeeper_sso_oidc` read an OIDC provider bootstrapped from `OIDC_*` environment variables (#29). Artifact Keeper returns its internal `env_owned_keys` array inside `attribute_mapping` (artifact-keeper#7506), which failed the decode of every OIDC read, the list behind the data source included. The client now keeps only the string claim mappings, so the array causes no diff
- `artifactkeeper_sso_oidc` keeps the boolean settings an admin set in `attribute_mapping` (`rp_initiated_logout`, `fetch_userinfo_groups`) and the env bootstrap's `env_owned_keys` when it updates the mapping. The provider replaces the whole mapping on update and only models the string claim mappings, so these were wiped before
- `artifactkeeper_repository` destroy waits until the repository is really gone. Since 1.12.0 the delete answers with a background job that removes the row a moment later, so a signing key, project or other object the repository referenced could fail to delete right after it. The wait polls the job and stops once the row is gone (the object purge carries on), 10 minutes at most
- Toggling `is_enabled` on `artifactkeeper_webhook`, or any in-place update of `artifactkeeper_curation_rule`, no longer plans a replacement when an optional computed attribute (`payload_template`, `event_schema_version`, `signing_mode`, `secret`, `scope`) is left unset
- `artifactkeeper_lifecycle_policy` no longer sends `repository_ids` on update when the configuration leaves it unset. It sent the state's copy, which could attach a repository again that was detached in the same run. Unset, it now shows as known after apply on an update and is read back
- A failed `rotation_trigger` rotation of `artifactkeeper_signing_key` keeps the previous trigger in state, so the next apply retries it

### Security

- Dependencies of the docs tool brought to current (`yuin/goldmark` 1.8.8, `goldmark/frontmatter` 0.3.0, `Masterminds/sprig` 3.3.0, `BurntSushi/toml` 1.6.0, `golang.org/x/exp` and friends), the provider's own tree was already current. Release builds use GoReleaser 2.20.7. The toolchain stays on go1.26.12, the latest 1.26 patch. `govulncheck ./...` and `govulncheck -test ./...` report nothing

## [1.13.3] - 2026-12-23

Validated against Artifact Keeper 1.13.3. `artifactkeeper_repository_os_release` and the `repository_ids` of `artifactkeeper_api_token` and `artifactkeeper_user_api_token` need 1.13.3, the rest works from 1.12.0 on.

### Added

- **`artifactkeeper_repository_os_release`** (Artifact Keeper 1.13.3): the distribution release (`debian:12`, `rhel:9`, `alpine:3.22`, ...) a hosted Debian, RPM or Alpine repository's packages are graded on. Destroying it clears the setting
- `repository_ids` on `artifactkeeper_api_token` and `artifactkeeper_user_api_token`, read from Artifact Keeper 1.13.3 on

### Changed

- `repo_selector` on `artifactkeeper_api_token` and `artifactkeeper_user_api_token` is read back from Artifact Keeper 1.13.3 on, so an imported token or a selector changed outside Terraform shows up. Older servers keep the configured value
- `repo_selector` and `repository_ids` on `artifactkeeper_service_account_token` are read back too, so an imported token shows its restriction. The same ids in another order keep the configured list, a server that does not report them keeps the configured values
- `artifactkeeper_permission.target_type` documents `project`
- Go dependencies bumped: `golang.org/x/crypto` 0.62.0, `golang.org/x/mod` 0.44.0, `golang.org/x/tools` 0.54.0, `hashicorp/hcl/v2` 2.26.0, `zclconf/go-cty` 1.20.1, `genproto/googleapis/rpc` to current. The direct dependencies, toolchain go1.26.12 and the action pins were already current

### Deprecated

- `max_upload_size_bytes` on `artifactkeeper_system_settings`: Artifact Keeper 1.12 and later no longer accept it, the limit is `MAX_UPLOAD_SIZE` on the server. A configured value is ignored, never sent and kept in state as written, so existing configurations still apply and re-plan empty with a deprecation warning. Left unset, the server's value is read back. Remove it from configurations that set it

### Fixed

- `artifactkeeper_repository` no longer plans a replace after `terraform import`, which destroyed the repository and its artifacts. `storage_backend` is read back from the server (Artifact Keeper 1.11.0+, artifact-keeper#3917) and is now Optional and Computed, so a config that omits it keeps the server's backend. Changing a configured value still replaces the repository. On older servers an imported repository adopts the configured value in place. `data.artifactkeeper_repository` reports it too. Thanks @cbachhuber for #5

## [1.13.1] - 2026-12-14

Validated against Artifact Keeper 1.13.1. Every configuration write of 1.13.0 is modelled, the new attributes and resource need 1.13.0 and the rest works from 1.12.0 on.

### Added

- **`artifactkeeper_repository_upstream_limits`** (Artifact Keeper 1.13.0): the largest object a Remote reads from its upstream (`max_object_bytes`) and its daily upstream byte budget (`bytes_per_day`). Destroying it removes both limits
- On `artifactkeeper_repository`, in place: `composer_upstream_search` (Composer Remote, forward `search.json` upstream) and `generic_forwarded_query_params` (Generic Remote, query parameters forwarded upstream, a set since the backend sorts it). The same fields are on `data.artifactkeeper_repository`
- `build_retention_days` and `build_retention_keep_last` on `artifactkeeper_system_settings`, null and never sent on older backends

### Fixed

- `artifactkeeper_lifecycle_policy` keeps `repository_id` null when the policy is scoped through a single-element `repository_ids` (#21)

### Changed

- Go dependencies bumped, toolchain go1.26.12, GoReleaser 2.20.6

## [1.12.4] - 2026-12-04

Validated against Artifact Keeper 1.12.4. Every configuration write of 1.12.4 is modelled. `repo_selector` on `artifactkeeper_user_api_token` needs 1.12.4, the rest works from 1.12.0 on.

### Added

- **Every configuration write of Artifact Keeper 1.12.4 is now modelled.** Seven new resources: `artifactkeeper_repository_upstream_mode` (cache-only Remotes), `artifactkeeper_repository_on_upstream_not_found` (keep a cached copy the upstream deleted), `artifactkeeper_repository_stale_if_error_grace`, `artifactkeeper_repository_proxy_cache_cap`, `artifactkeeper_repository_uncataloged_policy`, `artifactkeeper_mcp_namespace_proof` (its `challenge` feeds a DNS or web resource) and `artifactkeeper_sso_oidc_group` (an OIDC-owned group created before the first login, so it can be granted in the same apply)
- On `artifactkeeper_repository`, in place: `repodata_mode` (local RPM), `virtual_member_fallback` (virtual), `curation_source_repository_key` with the computed `curation_source_repo_id` (staging), and the MCP registry settings `mcp_package_policy`, `mcp_package_repos`, `mcp_namespace_allow`, `mcp_server_deny`, `mcp_remote_posture`, `mcp_remote_posture_locked`, `mcp_auto_approve_namespaces`, `mcp_oci_floating_tag_policy`, `mcp_probe_remotes`, `mcp_probe_remotes_locked`, `mcp_require_oci_label`, `mcp_require_namespace_grant`, `mcp_remote_mode`, `mcp_sandbox_introspection`, `mcp_require_bundle_signature` and `mcp_remote_sync_paused`. The same fields are on `data.artifactkeeper_repository`
- `repo_selector` on `artifactkeeper_user_api_token` needs Artifact Keeper 1.12.4, older backends refuse the field with 400

- **1.12 fields on existing resources**, each updated in place unless noted: `hidden_nav_items` and `upstream_jobs_paused` (with `upstream_jobs_paused_source` and `upstream_jobs_paused_in_force`) on `artifactkeeper_runtime_settings`, `block_uncataloged` on `artifactkeeper_security_policy`, `accepted_grade_status` on `artifactkeeper_promotion_rule` and `artifactkeeper_quality_gate`, `instance_locked` on `artifactkeeper_age_gate` and `artifactkeeper_repository_security`, `sync_filter` on `artifactkeeper_peer` and `repo_selector` on `artifactkeeper_user_api_token` (both set at creation only and never returned, so a change replaces the resource)
- **`is_admin`** on `artifactkeeper_service_account`. The server creates service accounts as non-administrators and the service-account endpoints neither accept nor return the flag, but a service account is a row in `users`, so the provider sets it with `PATCH /users/{id}` and reads it with `GET /users/{id}`. Lets a configuration give its own automation an administrator service account instead of a local user. A token of such an account is an administrator only when minted with the `admin` (or `*`) scope, the scope gate is unchanged
- **`token_ttl_secs`** on `artifactkeeper_ci_oidc_provider` (Artifact Keeper 1.12.0): the lifetime in seconds of the access token an exchange through the provider mints, `60` to `3600`, default `900`
- **Write-only `_wo` variants for caller-supplied secrets** (#6), each with a `_wo_version` to send a new value. The value is never stored in plan or state and needs Terraform 1.11+ or OpenTofu 1.11+, the plain attributes are unchanged and still work down to the 1.5.7 floor
- In place on a `_wo_version` change: `password_wo` on `artifactkeeper_repository_upstream_auth` and `artifactkeeper_user`, `client_secret_wo` on `artifactkeeper_sso_oidc`, `bind_password_wo` on `artifactkeeper_sso_ldap`, `proxy_url_wo` (the whole URL) on `artifactkeeper_repository_egress_proxy`
- New resource on a `_wo_version` change, like the plain attribute: `secret_wo` on `artifactkeeper_webhook` (caller-supplied secrets only), `api_key_wo` on `artifactkeeper_peer` and `artifactkeeper_remote_instance`, `credential_token_wo` and `credential_password_wo` on `artifactkeeper_migration_source`
- `client_secret` on `artifactkeeper_sso_oidc` and `api_key` on `artifactkeeper_peer` and `artifactkeeper_remote_instance` are no longer required on their own, exactly one of the attribute and its `_wo` variant is

### Fixed

- `artifactkeeper_lifecycle_policy` with `enabled = false` was created enabled and switched off by a follow-up update, so it ran briefly. The create request now sends `enabled` (Artifact Keeper 1.9.0+), the follow-up update stays for older servers (#19, @TimStricker)
- Updating an `artifactkeeper_promotion_rule` that does not set `allowed_licenses` failed with an inconsistent result (`was null, but now []`): the update sends an empty list, which the server echoes back. An unset list now stays unset
- Removing `password` from an `artifactkeeper_user` config kept the old value in state, which Terraform reports as an inconsistent result. The password is left as is on the server and dropped from state

### Security

- Indirect tree bumped again, including the test-only part `go get -u ./...` skips: `ProtonMail/go-crypto` 1.5.2, `cloudflare/circl` 1.6.5, `hashicorp/hc-install` 0.10.1, `hashicorp/terraform-exec` 0.26.0, `hashicorp/terraform-json` 0.29.0, `hashicorp/terraform-plugin-sdk/v2` 2.41.1, `hashicorp/hcl/v2` 2.25.0, `zclconf/go-cty` 1.20.0, `golang.org/x/tools` 0.53.0, `genproto/googleapis/rpc` to current. `govulncheck` (with `-test` too) reports nothing
- The release workflow pins GoReleaser to v2.20.3 instead of floating on `~> v2`
- Dependencies bumped for advisories reported against the provider binary: `golang.org/x/net` 0.58.0 to 0.63.0 (GO-2026-6612 and others), `golang.org/x/crypto` 0.55.0 to 0.59.0, `golang.org/x/mod` to 0.43.0, `github.com/yuin/goldmark` to 1.7.17, plus the rest of the indirect tree to current (`google.golang.org/grpc` 1.85.0, `google.golang.org/protobuf` 1.36.12, `hashicorp/go-plugin` 1.8.0). The direct dependencies were already current, `govulncheck ./...` reports nothing
- `toolchain go1.26.11` in `go.mod`: the new `go 1.26.0` line would otherwise make the release workflows build with Go 1.26.0 and its stdlib HTTP/2 advisories

## [1.12.1] - 2026-11-18

Validated against Artifact Keeper 1.12.1, which is 1.12.0 plus the Windows build fix and a dependency update. No route, request or response the provider uses changed, so 1.12.0 and 1.12.1 both work with this release.

### Fixed

- **`artifactkeeper_repository_upstream_filter` failed with "Provider produced inconsistent result after apply" when `include_patterns` or `exclude_patterns` was `[]`** (#7). The API answers `[]` for an empty and an unset list alike and the provider read both back as null, it now keeps what the config says
- **Clearing `allowed_licenses` on `artifactkeeper_promotion_rule` or `npm_allowed_name_patterns` on `artifactkeeper_repository` did nothing.** The empty list was left out of the update, so the backend kept the old values and the apply failed with an inconsistent result. Both are sent now, and removing `allowed_licenses` from the config clears it
- **The same `[]` failure as #7 on other resources:** `entries` and `subdirs` on `artifactkeeper_repository_allowlist`, `allowed_scopes` on `artifactkeeper_repository_npm_scope_policy`, `allowed_licenses` on `artifactkeeper_promotion_rule`, `allowed_repo_ids` and `group_binding_ids` on `artifactkeeper_ci_oidc_identity_mapping`, `npm_allowed_name_patterns` on `artifactkeeper_repository`, `headers = {}` on `artifactkeeper_webhook`, and every selector and filter list or map on `artifactkeeper_sync_policy` (a selector or filter with only empty fields too)
- **`scopes = []` on `artifactkeeper_api_token` and `artifactkeeper_sso_oidc` is refused at plan time.** The backend stores its default scopes for an empty list, so the apply used to fail with an inconsistent result after the object was created

## [1.12.0] - 2026-11-18

Validated against Artifact Keeper 1.12.0. No management route the provider calls moved, and the only consumed field removed is `allow_anonymous_download` on `/admin/settings` (#5652).

### Fixed

- **`artifactkeeper_system_settings` failed every apply against 1.12.0** with 400 `allow_anonymous_download was never enforced and has been removed`. The provider sent the field on every write, it now sends it only when the backend still reports it or the config sets it. The attribute is deprecated and reads null on 1.12.0, anonymous access is `guest_access_enabled` on `artifactkeeper_runtime_settings`.

### Upgrade notes from the backend

- `max_upload_size_bytes` on `artifactkeeper_system_settings` is read-only from 1.12.0 (`MAX_UPLOAD_SIZE`), a value other than the one in force is refused with 400.
- Quality gates and promotion rules created on 1.12.0 default to `accepted_grade_status = rated` and fail closed on a repository that is not fully assessed, existing ones keep `any`. The provider does not model the field yet.

## [1.11.12] - 2026-11-09

Validated against Artifact Keeper 1.11.12. No management route moved (516 documented routes at
1.11.11 and 1.11.12) and no field the provider reads or sends was removed, renamed or retyped.
1.11.11 needed no provider change.

### Changed

- **`replication_mode = "pull"` is refused at plan time** on `artifactkeeper_peer_repository_subscription`
  and `artifactkeeper_sync_policy`. Since 1.11.12 (#5293) the backend refuses it with 400: `pull` never
  created a sync task, so those subscriptions never replicated anything. Use `push` or `mirror`.
  Subscriptions stored as `pull` before the upgrade are left as they are, the backend names them at
  startup.
- `artifactkeeper_sync_policy.replication_mode` accepts `none`.

### Fixed

- An API error with an empty body now names the HTTP status (`status 405: Method Not Allowed`)
  instead of ending in `status 405: `.
- The registry landing page and README example pinned `~> 1.11.0`, `examples/complete` `~> 1.10.2`.

### Upgrade notes from the backend

- A peer subscription that names no `replication_mode` is stored as `push`, it was `pull` (#5293).
- `POST /repositories` applies `quarantine_*` and `virtual_metadata_partial` (it dropped them) and
  refuses the update-only settings with 400. The provider still sets those with a follow-up PATCH,
  so nothing changes for it.
- Binding a non-`gpg` signing key to a Debian, RPM or pacman repository, or turning on metadata
  signing with one bound, is refused with 400 (#5198).
- Peer list, discovery, label and transfer reads are admin-only (#5427).

## [1.11.10] - 2026-10-30

Validated against Artifact Keeper 1.11.10. No route moved and no field the provider reads or
sends was removed, renamed or retyped between 1.11.0 and 1.11.10 (516 documented routes at
both). Two upstream guardrails needed new attributes.

### Added

- **`allow_public_with_upstream_credentials`** on `artifactkeeper_repository` and
  `artifactkeeper_repository_upstream_auth`. Since 1.11.1 (#4662) making a credentialed
  repository public, or giving a public one credentials, is refused with 400
  `PUBLIC_REMOTE_UPSTREAM_CREDENTIALS` unless this is `true`. Repositories already in that
  state before the upgrade keep working.
- **`artifactkeeper_repository_allowlist.scope`**: `all_members` or `remote_only`. Since
  1.11.9 (#5055) the list filters hosted members too by default; `remote_only` restores the
  earlier behaviour. Sent only when set, so older backends are unaffected.

### Fixed

- **`data.artifactkeeper_repository` reads again.** Since 1.11.0 every read failed with a Value Conversion Error: the data source schema lacked six attributes the shared model gained (`visibility`, `repodata_depth` and the write-only flags). Unit tests now pin the schema to the model.
- `artifactkeeper_peer_network_profile` works against 1.11.7 and later, where upstream
  mounted the missing `/:id` route segment (#4884).

### Upgrade notes from the backend

- Behind a trusted proxy, permission `allowed_cidrs` stop matching until
  `XFF_TRUSTED_FOR_AUTHZ=true` is set (1.11.1).
- A CI OIDC provider `audience` of `https://kubernetes.default.svc` is refused (1.11.1).

## [1.11.0] - 2026-10-14

Validated against Artifact Keeper 1.11.0. No route moved and no field the provider reads or
sends was removed or retyped: 516 documented routes against 470 at 1.10.2, 46 added, none
removed, and the apparent removals in the struct diff are relaxations (`is_public` and
`trusted_gpg_key` became optional on the repository requests). Every declarative write the
backend and the web UI offer is now modelled; the rest are imperative actions, workflow
decisions or data-plane writes (see MAINTAINING.md).

### Changed

- **`artifactkeeper_lifecycle_policy` scope semantics follow 1.11.0.** A policy with no
  repository is now dormant, not global (migration 233). New `applies_to_all` and
  `repository_ids` express the two scopes; `repository_id` keeps working and is deprecated
  upstream. Upgrade note from the backend: stop every old replica and the lifecycle
  scheduler before migration 233 runs, and expect a policy assigned to a Remote repository
  to start reclaiming its proxy cache.
- **`artifactkeeper_user.password` changes in place** through `POST /users/{id}/password`,
  as an admin does in the UI. It used to force a new user, losing its memberships.
- **`artifactkeeper_ci_oidc_identity_mapping.allowed_repo_ids`** can now be removed from
  config to lift the restriction: 1.11.0 accepts `null` on update, and the provider sends it.
- `artifactkeeper_repository_security.block_on_policy_violation` documents what `false`
  really does upstream (block on any finding).

### Added

- `artifactkeeper_repository_security.proxy_scan_action = "record_only"`: scan and record
  every proxied pull, never block (#3645).
- `artifactkeeper_repository.visibility` (`public`, `internal`, `private`), which
  supersedes `is_public`; plus `repodata_depth`, `oci_trusted_bearer_realms`,
  `npm_virtual_isolate_hosted_names` and `virtual_metadata_partial`.
- `artifactkeeper_permission.allowed_cidrs` and `principal_type = "anonymous"`, for
  IP-restricted anonymous downloads (#1849).
- `artifactkeeper_webhook.signing_mode` (`hmac`, `asymmetric`, `both`).
- `artifactkeeper_signing_key.algorithm = "ed25519"` for `gpg` keys.
- `artifactkeeper_security_policy.predicates`, the origin and conda policy predicates.
- `artifactkeeper_ci_oidc_provider.key_source` / `static_jwks` and
  `artifactkeeper_ci_oidc_identity_mapping.group_binding_ids`.
- `artifactkeeper_lifecycle_policy.policy_type = "composite"`.
- New resources: `artifactkeeper_runtime_settings` (guest access without a restart),
  `artifactkeeper_system_banner`, `artifactkeeper_repository_upstream_filter` and
  `artifactkeeper_repository_allowlist` (virtual conda channels).

## [1.10.2] - 2026-10-05

Validated against Artifact Keeper 1.10.2, a token-scoping security release. No route moved
and no field was removed; the struct diff is one added field (`repo_selector` on
`POST /auth/tokens`) plus `deny_unknown_fields` on all five token-mint requests, and every
field the provider sends is in those structs.

### Fixed

- **`artifactkeeper_webhook` no longer replaces a webhook with `headers` on every apply.**
  1.10.2 returns header values redacted as `***` (#3901), and `headers` forces replacement,
  so each refresh planned a destroy and create. Values are now kept from state wherever the
  API redacts them; a header added or removed server-side still shows as drift. `headers` is
  now sensitive. An imported webhook cannot recover its header values, so it plans a
  replacement until they are in config.

### Added

- **`artifactkeeper_api_token.repo_selector`**, the repository scope the web UI's Access
  Tokens page sets on a personal token, which 1.10.2 is the first release to store and
  enforce (#4224). When set, the token is minted through `POST /auth/tokens`, the only
  personal-token endpoint that takes a selector. Needs 1.10.2: older backends dropped it and
  minted the token unrestricted.
- **`write:findings`** is accepted in token `scopes` (#3411); plan-time validation rejected it.

### Behaviour changes in 1.10.2 that need no provider change

- Token mints refuse an empty or unknown-key `repo_selector`, and a service-account
  `repository_ids = []`, with a 400.
- Repository management through a token now needs `write:repositories` (`read:` for reads,
  `delete:repositories` to destroy). Admin and `*` tokens are unaffected.
- A token minted by a repository-restricted credential inherits its restriction, and
  naming a different one is a 403.

## [1.10.1] - 2026-09-28

Validated against Artifact Keeper 1.10.1. The route table moves for the first time since
1.8.0: **457 endpoints at 1.9.1, 473 at 1.10.1**, sixteen added and nothing removed. The
struct diff finds 337 added fields and sixteen apparent removals, and every one of the
sixteen is a non-break: two are relaxations (`AuthConfig.admin_break_glass_enabled` went
`bool` to `Option<bool>`, `CiTokenRequest.provider_id` gained `#[serde(default)]`), twelve
belong to internal service structs (`PluginService`, `ArtifactService`) or to the WASM
plugin payloads the provider never touches (`WebhookPayload`, `ValidatorResult`), one is a
doc-comment line the extractor mis-read as a field, and the last is a genuine tightening on
an endpoint the provider never calls (`StorageGcRequest.dry_run` lost its default, so
`POST /admin/storage/gc` now requires it).

Two of the sixteen new routes are declarative, the token-policy `GET`/`PUT` pair. The other
fourteen are the image-build engine (eight routes, builds and their logs), two maintenance
backfills, the external-findings ingest and three PyPI JSON routes: imperative actions, CI
data or package wire protocol. Its `image-builds/settings` read looks declarative and is
not: `ImageBuildSettings::from_env()` means the whole block is environment-owned, with no
write path. See
[MAINTAINING.md](MAINTAINING.md#capability-gaps-backend-offers-provider-doesnt-model) for
the bucketing.

### Added

- **`artifactkeeper_token_policy`**: the mint-time API token expiration policy
  (`GET/PUT /admin/settings/token-policy`, #3460): `require_expiration`, the accepted
  `min_days`/`max_days` band, the `default_days` applied when an enforced mint omits one,
  and whether service accounts are in scope. A singleton like `totp_policy`, with the same
  no-op destroy, and it is the admin UI's token-expiry card expressed as code.
- **`artifactkeeper_repository_upstream_auth` speaks AWS** (#1559): `auth_type` accepts
  `aws_ecr` and `aws_codeartifact` (the validator rejected them at plan time before), and a
  new `aws` block carries `region`, `registry_id`, `domain`, `domain_owner` and
  `duration_seconds`. No secret goes in it: the identity comes from the backend process's
  own credential chain.
- **`artifactkeeper_sso_saml.slug`** (#2583): the URL-safe alias the public SAML login and
  ACS routes accept in place of the config's UUID, so a deployment rebuilt from scratch
  keeps the ACS URL its IdP is registered with.

### Upgrade notes

- **`token_policy` fails with `409` when `API_TOKEN_EXPIRATION_REQUIRED` is set.** The
  environment pin wins over the stored row in both directions and the backend refuses the
  write outright rather than accepting it silently, so pick one owner: the variables or
  this resource. `source` and `editable` report which is in force.
- **A `slug` cannot be cleared, only replaced.** The backend preserves the stored value
  when an update omits the field, deliberately, so an ACS URL an IdP already knows cannot
  be dropped by a config that forgot to mention it. Dropping the attribute therefore keeps
  the stored slug rather than unsetting it.
- **The `aws` block is write-only, like the credentials beside it.** The backend returns
  neither, so every apply re-sends them and drift in the AWS settings is invisible to
  `terraform plan`. `configured`/`configured_auth_type` still show whether auth exists and
  of what type.
- **1.10.0 renumbered nothing and 1.10.1 adds no migration**, so the backend hop itself is
  a plain image swap as far as this provider is concerned.

## [1.9.1] - 2026-09-14

Validated against Artifact Keeper 1.9.1. 141 commits and 121 backend source files since
1.8.0, and almost none of it is API shape: the documented route table is **identical** at
both tags (457 endpoints, nothing added, nothing removed), and the mechanical struct diff
finds no removal, rename or retype — the eleven fields that look dropped are the same
fields re-declared with `#[serde(default)]`, a relaxation. 1.9.0 and 1.9.1 are a security
and correctness line: existence-hiding 404s on the artifact and `/v2` read paths, NUL-byte
refusals, bounded archive extraction, and generic login-failure text. None of that is
config surface, so the provider is a drop-in.

### Changed

- `artifactkeeper_project_membership` accepts `principal_type = "service_account"`. The
  write plane refused it while the read plane had resolved service-account grants on a
  `project` target since 1.6.0, so an operator managing access by project had no grant
  channel for a service account at all (#3700). The type/id correspondence check is
  unchanged, so naming a person's id as a `service_account` is still a `400`. Against a
  backend older than 1.9.1 the backend rejects the value; the provider no longer does.

### Upgrade notes

- **`artifactkeeper_repository_cache_ttl` reads back `300` where it read `86400`.**
  `GET /repositories/{key}/cache-ttl` reported a 24-hour default for a repository with no
  stored override while the proxy actually applied the cache classifier's 5-minute
  mutable-path default; the endpoint now reports what the proxy applies (#3721). Nothing
  about caching changed. A repository this resource manages stores a row and is unaffected;
  the new value shows up when you import or refresh one that never had an override.
- **A TOTP-free admin still cannot use username/password auth if a policy is set**, and the
  first-boot setup gate now names the endpoint it wants: rotate through
  `POST /users/{id}/password`, not `POST /profile/password`, which the gate blocks.
  `docker-compose.test.yml` documents the sequence.

### Security

- Bumped three transitively-required modules that `govulncheck` reported as reachable from
  provider code: `google.golang.org/grpc` 1.79.3 → 1.83.2, `golang.org/x/net` 0.52.0 →
  0.58.0, `golang.org/x/text` 0.36.0 → 0.41.0. Five advisories, all on the plugin's own gRPC
  server (`providerserver.Serve`) and the HTTP client's transport: GO-2026-6443 (the
  missing-authority server panic, CVE-2026-84445, which needs 1.83.2 and not the 1.83.1 the
  advisory's lower branch names), GO-2026-6348, GO-2026-6061, GO-2026-5970, GO-2026-5026.
  `govulncheck ./...` now reports nothing. All five direct dependencies were already current
  and no direct dependency moved.

### Not changed, and deliberately

- OIDC gained an `admin_group` convenience field on create and update (#3420). It is stored
  as `attribute_mapping.admin_group`, which `artifactkeeper_sso_oidc` already writes
  authoritatively through `attribute_mapping`, so there is nothing to add and no drift: a
  map that omits the key clears it, which is what a declarative config should do.
- `AdminUserResponse` gained `is_service_account` and `GET /users` gained a filter for it
  (#3634). Read-only discriminator and a query parameter; neither is settable.

## [1.8.2] - 2026-08-20

Provider-only release, still validated against Artifact Keeper 1.8.0, so
`ValidatedUpstreamVersion` is unchanged. Functionally identical to 1.8.0, plus a corrected
version pin in the registry landing page and examples.

**Use this rather than 1.8.0 or 1.8.1.** 1.8.0 shipped `~> 1.7.0` in the example config the
registry renders as its landing page. Rebuilding to fix that changed every archive checksum,
because GoReleaser derives archive timestamps from the commit, and the registry had already
recorded the originals. It keeps that index record even after the version is deleted and
re-ingested, so `terraform init` fails with `checksum list has unexpected SHA-256 hash`.
Rebuilding the original commit does not help either: three builds of the same tree produced
three different checksums, so the release is not reproducible and no rebuild can ever match a
recorded hash. Both numbers are unusable; a `~> 1.8.0` constraint resolves here.

## [1.8.0] - 2026-08-20

Validated against Artifact Keeper 1.8.0. A big release (40 commits, 109 backend source files)
that is nonetheless a drop-in: a mechanical diff of every serializable struct finds 227 added
fields and **no removal, rename or retype**, the enum diff finds no dropped variant, and the
only route that disappears is a package wire protocol path. Two of the endpoints 1.8.0 adds
are declarative config and are modelled here; the rest is proxy-scan visibility, the TOTP
enrollment exchange, and client-shape aliases for cargo and Helm.

### Added

- `artifactkeeper_repository_egress_proxy`: how one remote repository reaches its upstream.
  `mode` is `inherit` (follow the process-wide proxy environment), `direct` (bypass it) or
  `explicit` (this repository's own `proxy_url` and `no_proxy`). The per-repository setting
  replaces `HTTP_PROXY`/`NO_PROXY` for that repository rather than merging with them. The API
  returns `proxy_url` with credentials redacted to `***` and the URL normalised, so a
  configured value is kept verbatim and `proxy_credentials_configured` is the observable half.
  Destroy resets the repository to `inherit` rather than leaving an egress control behind.
- `artifactkeeper_totp_policy`: the system-wide 2FA enforcement policy (`disabled`,
  `required_for_admins`, `required_for_all`), plus computed `source` and `editable`. Two ways
  an apply fails with `409`, both deliberate: `TOTP_POLICY` in the environment pins the policy,
  and *tightening* it requires the admin the provider authenticates as to have TOTP enrolled
  already. Relaxing is never refused. Enrollment counts are in the response but not modelled;
  they're monitoring data that moves on its own.

### Changed

- A login that can't complete because the account owes a TOTP challenge or enrollment now fails
  with an error naming 2FA and pointing at token auth. 1.8.0 answers such a login with `200` and
  an empty `access_token`, which previously surfaced as a bare "no access_token was returned".

### Upgrade notes

- **`repository_security.block_on_policy_violation` means something new.** 1.8.0 adds an inline
  severity gate on proxy and OCI pulls (#3243/#3246) and derives it from fields this provider
  already writes, with no schema change to signal it. The flag is read as an opt-in to
  *thresholding*, so `false` now blocks on **any** finding; an absent scan-config row reads the
  same way, which reaches virtual repositories that never had one. A repository with
  `scan_on_proxy = true` and the flag off can start refusing artifacts on upgrade day off an
  unchanged Terraform config.
- **`artifactkeeper_peer_network_profile` does not work against any released backend**, and did
  not against 1.7.4 either. It sends `PUT /peers/{id}/network-profile`, which is where the
  handler's doc comment, its OpenAPI annotation and its unit test all place it, but `routes.rs`
  merges the router into the `/peers` nest without the `/:id` prefix. The only mounted path is
  `PUT /api/v1/peers/network-profile`, served by a handler that extracts a peer id from a route
  that has none. Needs an upstream fix; the resource is inert until then.

### Coverage

Every one of the 455 documented endpoints on 1.8.0 was classified, and all 143 request structs
were field-diffed against the client, with nothing left unclassified — see
[MAINTAINING.md](MAINTAINING.md#capability-gaps-backend-offers-provider-doesnt-model). The
acceptance suite was run live against the 1.8.0 image: 14 pass, 0 fail.

## [1.7.4] - 2026-08-14

Validated against Artifact Keeper 1.7.4, with the acceptance suite run live against that
backend image. The quietest bump yet on the provider's side: `routes.rs` is byte-identical
between 1.7.1 and 1.7.4, and a struct-level diff of the entire API surface finds two added
fields and nothing removed, renamed or retyped. One of the two is `repo_mappings`, which this
release ships. (There is no 1.7.2 upstream; 1.7.3 carries the work and 1.7.4 is
security-only.)

### Added

- `artifactkeeper_migration_job`: `repo_mappings` attribute, a source repo key -> target key
  map that renames repositories as they migrate (Artifact Keeper 1.7.3, #3035). Sources you
  don't list keep their name, and a renamed member of a migrated virtual repository keeps its
  membership. An existing target is reused and the source's artifacts merge into it. Pair it
  with `include_repos`, which lists the *source* keys. Changing the map replaces the job, like
  the rest of the migration config.

  Targets are validated like a hand-created repository key, and two sources may not share one
  destination. **Both checks run when the job runs, not when it is created**, so a bad map
  applies cleanly and then aborts the migration; `terraform apply` is not where you find out.
  Verified against 1.7.4: `POST /migrations` returns `201` for a duplicate target and for a
  malformed target key alike.

### Notes on the 1.7.3 backend, for anyone upgrading

No provider change was needed for these, but they change what the same config does:

- **The fine-grained permissions API is admin-only** (#3229). `GET /permissions`,
  `GET /permissions/{id}` and `DELETE /permissions/{id}` now require admin, joining the writes.
  A non-admin token that managed `artifactkeeper_permission` will start getting `403` on read
  and destroy. The usual IaC posture (a global-admin token) is unaffected.
- **`artifactkeeper_repository_npm_scope_policy` accepts an inactive payload on non-remote
  repositories** (#3304), where create/update previously rejected it.
- **Docker Hub pull-through now authenticates anonymously** even when upstream credentials are
  set, a consequence of the GHSA-78h6 fix. If you set `artifactkeeper_repository_upstream_auth`
  on a Docker Hub proxy to lift rate limits, it no longer has that effect, and the advisory asks
  you to rotate those credentials.
- **Storage totals step up on upgrade day** (#3134, #3249): OCI blob and proxy-cached bytes now
  count. Display-only, quota admission is unchanged, but alerts on storage growth will fire.

## [1.7.1] - 2026-08-07

Validated against Artifact Keeper 1.7.1, with the acceptance suite run live against that
backend image. A struct-level diff of the whole 1.7.0 → 1.7.1 API surface shows additions
only: nothing the provider reads or sends was removed, renamed, or retyped, so this is a
drop-in upgrade. Alongside the one new backend field, this release closes the last two
API-only coverage gaps and makes the identity data sources usable without knowing a UUID
up front.

### Added

- `artifactkeeper_age_gate`: `mode` attribute (Artifact Keeper 1.7.1, #2264). Chooses the
  timestamp the age is measured from, `upstream_publish_time` (server default) or
  `first_seen`. Omit it to keep the repository's current mode. Note that **enabling** the
  gate now requires a format that can enforce the chosen mode: npm and pypi support both,
  go supports `first_seen` only.
- `artifactkeeper_peer_instance_label`: key/value labels on a peer instance, which
  `artifactkeeper_sync_policy` match rules select on. One resource per label, so peers
  managed elsewhere keep their own labels; the backend re-evaluates sync policies on write.
- `artifactkeeper_user_api_token`: mints an API token for a specific user
  (`POST /users/{id}/tokens`), which an admin can do on another user's behalf. Complements
  `artifactkeeper_api_token` (the caller's own token) and
  `artifactkeeper_service_account_token` (machine identities). `scopes` is required here,
  since this endpoint has no server-side default.
- `artifactkeeper_project` data source, looking a project up by `key` to resolve the UUID
  that `repository.project_id` and project memberships need.

### Changed

- `artifactkeeper_user` and `artifactkeeper_group` data sources now look up by `username`
  and `name` respectively, rather than requiring the UUID you were probably using the data
  source to find. `id` becomes a computed attribute. **Breaking for existing configs** that
  passed `id`: swap `id = "<uuid>"` for `username = "..."` / `name = "..."`.
- The acceptance suite covers the new surface: `age_gate` exercises `mode = "first_seen"`
  on an npm remote (hitting the (format, mode) enforcement path), and `user_api_token`
  mints a token for the test user.

## [1.7.0] - 2026-07-31

Validated against Artifact Keeper 1.7.0. No consumed route, field, or type was removed or
retyped, so the provider is drop-in from 1.6.x; this release adds the new settable surface and
closes several long-standing coverage gaps.

### Added

- Per-repository sub-config resources: `artifactkeeper_repository_security` (scan config:
  `scan_enabled`, `scan_on_upload`, `scan_on_proxy`, `block_on_policy_violation`,
  `severity_threshold`), `artifactkeeper_repository_cache_ttl` (proxy cache TTL),
  `artifactkeeper_repository_npm_scope_policy` (npm scope allow-list),
  `artifactkeeper_repository_routing_rules` (ordered proxy rewrite rules),
  `artifactkeeper_repository_pypi_track` (PEP 708 tracks, per project),
  `artifactkeeper_repository_upstream_auth` (upstream credentials; write-only, no read-back), and
  `artifactkeeper_repository_release_target` (staging-to-release link).
- `artifactkeeper_repository`: `curation_enabled` and `curation_default_action` (curation-rule
  enforcement on proxy paths), `curation_allow_unverified` (keyless RPM curation-sync opt-in,
  write-only), `quarantine_enabled` / `quarantine_duration_minutes` (upload quarantine hold),
  `npm_allowed_name_patterns` (npm glob allow-list), and a nested `debian` block (remote proxy
  distribution/component/architecture filter).
- `artifactkeeper_curation_rule`: typed rules via `rule_type` (`pattern`, `publisher_trust`,
  `popularity`), a JSON `config` for the engine parameters, and `scope` (`repository` / `global`).
- `artifactkeeper_repository_security`: `proxy_scan_action` (`fail_open` / `fail_closed`);
  `severity_threshold` now also accepts `info`.
- `artifactkeeper_sso_oidc`: `allow_legacy_rsa_keys`. `artifactkeeper_sso_ldap`:
  `insecure_skip_verify`, `ca_certificate` (write-only) / `has_ca_certificate`.
  `artifactkeeper_sso_saml`: `use_absolute_acs_url`, `map_groups_to_groups`.
- `artifactkeeper_group` (resource and data source): computed `external_source` (the SSO provider
  that owns the group, or null for a local group).
- Client-side scope-vocabulary validation on `artifactkeeper_api_token`,
  `artifactkeeper_service_account_token`, and `artifactkeeper_repo_token`, so an invalid scope
  fails at plan time rather than as a 400 at apply (the backend now enforces the vocabulary).
- `artifactkeeper_project_membership` resource: a user/group access grant (with its `actions`)
  on a project, inherited by every repository assigned to the project.

### Changed

- `artifactkeeper_group_membership` now reads all members (pages past the first 50).
- `artifactkeeper_sso_oidc` sends `attribute_mapping` authoritatively on update (removed keys are
  now deleted rather than merged).
- Corrected the `artifactkeeper_api_token` default-scope docs (`read` -> `read:artifacts`).

### Fixed

- `artifactkeeper_webhook` now captures the server-generated signing `secret` into state. The
  API returns it only once, on create; it was previously discarded and unrecoverable.
- `artifactkeeper_repository_upstream_auth` now reads back the repository's `configured` and
  `configured_auth_type`, so upstream credentials cleared out of band are detected as drift.

### Upgrade notes (Artifact Keeper 1.7.0 behavior changes)

- `artifactkeeper_migration_source` and `artifactkeeper_migration_job` now require an **admin**
  token: the `/migrations` API is admin-gated (was any authenticated user).
- Several per-repository writes now require repo-**admin** (repo `write` no longer suffices):
  `artifactkeeper_repository_security`, `_repository_routing_rules`, `_repository_pypi_track`,
  `_repository_upstream_auth`.
- `artifactkeeper_group_membership` cannot manage SSO-owned groups (the API returns 409); the new
  `external_source` attribute identifies them.

## [1.6.4] - 2026-07-29

Validated against Artifact Keeper 1.6.4.

### Added

- `artifactkeeper_migration_job` resource: create a migration job (in `pending` state) against a
  `migration_source`, scoped to repositories with `include_repos`. Terraform creates the job;
  starting, pausing, and cancelling it stay manual/imperative operations. Cached remote (proxy)
  artifacts are excluded unless `include_cached_remote` is set.
- `artifactkeeper_plugin` resource: install a WASM plugin from a git source and manage its
  enabled state and JSON `config`. Only git installs are modelled; zip/local uploads and reload
  stay manual.

## [1.6.3]

First public release. Validated against Artifact Keeper 1.6.3.

### Added

- Provider configuration via `endpoint` + `token` (or `username`/`password`), each
  overridable by `ARTIFACT_KEEPER_*` environment variables.
- 37 resources:
  - Repositories: `repository` (incl. `virtual` repos with ordered `members`,
    plus promotion/versioning/project/APT/GPG/upstream config),
    `repository_label`, `repository_signing_config`, `lifecycle_policy`, `age_gate`.
  - Projects: `project`.
  - Identity & access: `user`, `group`, `group_membership`, `user_role_assignment`,
    `permission`, `service_account`, `service_account_token`, `api_token`, `repo_token`.
  - SSO / auth: `sso_oidc`, `sso_ldap`, `sso_saml`, `ci_oidc_provider`,
    `ci_oidc_identity_mapping`.
  - Replication & migration: `peer`, `peer_repository_subscription`,
    `peer_network_profile`, `remote_instance`, `sync_policy`, `migration_source`.
  - Promotion & quality: `promotion_rule`, `quality_gate`, `curation_rule`,
    `security_policy`, `license_policy`.
  - Delivery & notifications: `webhook`, `signing_key`, `email_subscription`.
  - Instance settings: `system_settings`, `telemetry_settings`, `format_handler`.
- 3 data sources: `repository`, `user`, `group`.
- Import support on every resource.

[Unreleased]: https://github.com/nicola-preda/terraform-provider-artifact-keeper/compare/v1.13.4...HEAD
[1.13.4]: https://github.com/nicola-preda/terraform-provider-artifact-keeper/compare/v1.13.3...v1.13.4
[1.13.3]: https://github.com/nicola-preda/terraform-provider-artifact-keeper/compare/v1.13.1...v1.13.3
[1.13.1]: https://github.com/nicola-preda/terraform-provider-artifact-keeper/compare/v1.12.4...v1.13.1
[1.12.4]: https://github.com/nicola-preda/terraform-provider-artifact-keeper/compare/v1.12.1...v1.12.4
[1.12.1]: https://github.com/nicola-preda/terraform-provider-artifact-keeper/compare/v1.12.0...v1.12.1
[1.12.0]: https://github.com/nicola-preda/terraform-provider-artifact-keeper/compare/v1.11.12...v1.12.0
[1.11.12]: https://github.com/nicola-preda/terraform-provider-artifact-keeper/compare/v1.11.10...v1.11.12
[1.11.10]: https://github.com/nicola-preda/terraform-provider-artifact-keeper/compare/v1.11.0...v1.11.10
[1.11.0]: https://github.com/nicola-preda/terraform-provider-artifact-keeper/compare/v1.10.2...v1.11.0
[1.10.2]: https://github.com/nicola-preda/terraform-provider-artifact-keeper/compare/v1.10.1...v1.10.2
[1.10.1]: https://github.com/nicola-preda/terraform-provider-artifact-keeper/compare/v1.9.1...v1.10.1
[1.9.1]: https://github.com/nicola-preda/terraform-provider-artifact-keeper/compare/v1.8.2...v1.9.1
[1.8.2]: https://github.com/nicola-preda/terraform-provider-artifact-keeper/compare/v1.8.0...v1.8.2
[1.8.0]: https://github.com/nicola-preda/terraform-provider-artifact-keeper/compare/v1.7.1...v1.8.0
[1.7.4]: https://github.com/nicola-preda/terraform-provider-artifact-keeper/tree/06ddb3b3c8ec4f54369369acaf2500a9b0e8faf0
[1.7.1]: https://github.com/nicola-preda/terraform-provider-artifact-keeper/compare/v1.7.0...v1.7.1
[1.7.0]: https://github.com/nicola-preda/terraform-provider-artifact-keeper/compare/v1.6.4...v1.7.0
[1.6.4]: https://github.com/nicola-preda/terraform-provider-artifact-keeper/compare/v1.6.3...v1.6.4
[1.6.3]: https://github.com/nicola-preda/terraform-provider-artifact-keeper/releases/tag/v1.6.3
