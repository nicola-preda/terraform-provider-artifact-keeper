# Maintaining terraform-provider-artifact-keeper

How the provider maps onto the Artifact Keeper backend, and what to check when the
backend releases a new version.

## What this is

A Terraform provider (HashiCorp **terraform-plugin-framework**) that manages an
Artifact Keeper instance via its REST API at
`https://<host>/api/v1`. Two layers:

- `internal/client/`: a thin, framework-agnostic HTTP client. One file per API
  area, plus `client.go` (transport, `do()`, `APIError`, `IsNotFound`) and
  `auth.go` (`POST /auth/login`). Uses stock `encoding/json`, so **unknown
  response fields are ignored**; additive backend changes don't break it.
- `internal/provider/`: one `*_resource.go` per Terraform resource, mapping the
  client types onto framework schemas. `helpers.go` holds shared converters.

**Design principle:** Terraform attribute names mirror the API JSON field names
one-to-one (`repo_type`, `is_public`, `allow_anonymous_access`, …). Keep it that
way, no renaming, no camelCase.

## Backend = source of truth

The API is defined by the Rust backend at
`~/git/github.com/artifact-keeper/artifact-keeper` (tags `vX.Y.Z`). The provider
mirrors a **subset** of it. When the backend bumps versions, the provider does
not need changes unless a **consumed** endpoint/field changed.

- Routes: `backend/src/api/routes.rs` (all under `.nest("/api/v1", …)`).
- Request/response structs: in the per-area handler under
  `backend/src/api/handlers/`, or a service under `backend/src/services/`.
- Rust ⇒ required-ness: a bare field is **required** (client must send it or the
  request 400s); `Option<T>` or `#[serde(default)]` is **optional**.

## Compatibility status

| | |
|---|---|
| Validated against | **Artifact Keeper 1.13.4** (2026-12-23) |
| Provider changes needed | `artifactkeeper_sso_oidc` drops the non-string `env_owned_keys` from `attribute_mapping` (artifact-keeper#7506), token docs note the 1.13.4 parent binding, repository destroy waits for the delete job to drop the row |
| Acceptance suite | run live against the `ghcr.io` 1.13.4 image (arm64) on 2026-12-26: acceptance 36/36 (webhook secret rotation, a real MCP catalog seed and pin, proof verification refusal), the production-shaped config (89 resources), the extras and both empty-list configs apply, re-plan empty and destroy on OpenTofu 1.13.13 and 1.10.10, write-only round trips on 1.13.13 and plain secrets on 1.10.10, an env-bootstrapped OIDC provider imports with no `attribute_mapping` diff and a repository destroys before the signing key and project it referenced. Against 1.13.3 on 2026-12-23: acceptance 29/29, the production-shaped config (89 resources), the extras and both empty-list configs apply, re-plan empty and destroy on OpenTofu 1.13.11 and 1.10.10, write-only round trips on 1.13.11 and plain secrets on 1.10.10. Against 1.13.1 on 2026-12-14: acceptance 26/26. Against 1.13.0 on 2026-12-13: acceptance 26/26, the production-shaped config (89 resources), the extras and both empty-list configs apply, re-plan empty and destroy on OpenTofu 1.13.9 |

1.13.0 (185 commits over 1.12.4) moved or removed no route the provider calls. The documented route table gains eleven routes, the only configuration one is `GET/PUT /repositories/{key}/upstream-limits` (#6400, `max_object_bytes` and `bytes_per_day` of a Remote, a `PUT` replaces both), now `artifactkeeper_repository_upstream_limits`. The rest are runtime: build deletion (`DELETE /builds/{id}`, `POST /builds/delete`), conda warm-from-lockfile jobs (`/conda/{key}/warm`), the conda alias map reload and the vulnerability DB status read. Three settable fields arrived on existing objects, all modelled: `composer_upstream_search` (#6332) and `generic_forwarded_query_params` (#6563) on the repository, and `build_retention_days` / `build_retention_keep_last` on `/admin/settings`. The backend answers `generic_forwarded_query_params` sorted, so the attribute is a set. The struct diff's removals are retypes to `Option` (health score and grade, now nullable for unrated artifacts) and `QuarantineState` renamed `QuarantineStatus`, neither read by the provider. Web has no 1.13 tag (web 1.12.2 pairs with backend 1.12.7), web `main` only adds the build retention settings.

1.13.1 (9 commits over 1.13.0) is dependency CVE fixes and bug fixes: no route, migration or request field changes, nothing for the provider.

1.13.2 and 1.13.3 (72 commits over 1.13.1) are security and bug fixes. One configuration route arrived, `GET/PUT /repositories/{key}/security/os-release` (GHSA-x3mh-8r9w-7f29), now `artifactkeeper_repository_os_release`, and the token listings return `repo_selector` and `repository_ids` (#7117), now read back on `artifactkeeper_api_token` and `artifactkeeper_user_api_token`. The service account token listing has returned both since 1.10, now read back on `artifactkeeper_service_account_token` too. The struct diff's other route removals are handlers that turned `pub(crate)`, which `drift.py` does not match, the routes are unchanged. REST routes now hold a credential to its scope and repository restriction (GHSA-gj2p-hv3v-g2cr), so the provider needs an unrestricted admin token. Since 1.11.0 the repository read returns `storage_backend` (#3917), which the provider now reads back.

1.13.4 (4 commits over 1.13.3, the 24 advisory fixes of #7452) keeps the route table and every request and response struct the provider uses. Behaviour that reaches the provider: a token minted through an API token expires no later than it and is revoked with it (GHSA-756c-4f93-5cmr, migration 488), so tokens the provider mints with its own API token go when that token goes and the next plan recreates them, a provider that signs in with a password mints unbound ones. Remote instances need a session or an unrestricted `*` / `admin` token (GHSA-5xp5-jrw2-8334). A management request body over 1 MiB answers 413 (`CONTROL_BODY_LIMIT_BYTES`), plugin install keeps its own limit. An OIDC provider bootstrapped from `OIDC_*` env vars returns an `env_owned_keys` array inside `attribute_mapping` (artifact-keeper#7506, also on 1.13.3), which the provider now drops on read. A repository delete has answered 202 with a job since 1.12.0 (`GET /repository-deletions/{id}`), the key stops resolving at once but the row goes a moment later, so the repository resource now waits until the job is past `delete_rows`.

1.12.4 (64 commits over 1.12.2) keeps the documented route table identical, 583 routes at both tags. The only request field added is `CreateUserApiTokenRequest.repo_selector` (#5643), so `artifactkeeper_user_api_token.repo_selector` works from 1.12.4 on and older backends refuse it (the struct is `deny_unknown_fields`). Two behaviours changed with no schema change: an unknown `/api/v1` path answers a plain 404 `Not found` instead of falling through to the format routes (#5656), and a repository create or update that sets `versioning_enabled` on a format it does nothing for answers with a `Warning: 299` header (#6063). `release/1.12.x` holds 8 unreleased fixes past 1.12.4 (proxy retries, npm attestation URLs, conda upload timeouts, Hugging Face revalidation, scanner lockfiles, a permissions query), none of them API shape.

Coverage against 1.12.4, both ways: 313 documented write routes, the provider calls 116 (plus the unannotated `PUT .../npm-scope-policy`, the profile token routes and the `/{action}` enable toggles). Of the 197 it does not call, the configuration ones were the Remote knobs (`upstream-mode`, `on-upstream-not-found`, `stale-if-error-grace`, `proxy-cache-cap`), `security/uncataloged-policy`, `admin/mcp/namespace-proofs` and `admin/sso/oidc/{id}/groups`, all modelled now, plus the repository fields `repodata_mode`, `virtual_member_fallback`, `curation_source_repository_key` and the 16 flat MCP settings. The rest are runtime actions, data plane, auth flows, incremental variants of whole-set writes (`POST/DELETE .../members/{key}`, `PUT/DELETE .../lifecycle/{id}/repositories/{id}`, the whole-set label `PUT`s) or `POST /repositories/{key}/environments`, which ingests a lockfile (CI data, not configuration). Web 1.12.1 (SDK 1.7.0 plus its hand-written calls) makes 194 writes, 107 not called by the provider, all in the same buckets, and its rate-limit exemption page still calls routes the backend lacks. OIDC `admin_group` is `attribute_mapping.admin_group`, which `sso_oidc` already owns. `upstream_mode`, `egress_proxy`, `member_repos` and the npm scope fields on `CreateRepositoryRequest` stay off `repository`: their own resources own them.

1.12.1 (one commit over 1.12.0) touches no handler, model, route or migration, only `services/oci_rootfs.rs`, the OpenAPI version string, release files and `Cargo.lock`.

1.12.0 (479 commits over 1.11.12) moved or removed no route the provider calls, 148 documented routes were added. The struct diff's 13 apparent removals are retypes to `Option` (`UpdateRepositoryRequest.description` and `quota_bytes` became `Option<Option<…>>`, so `null` clears them, score `grade` became nullable, `download_count` optional), internal rows, and the one real removal: `SystemSettings.allow_anonymous_download` (#5652), which `POST /admin/settings` now refuses with 400. `max_upload_size_bytes` there is the `MAX_UPLOAD_SIZE` in force and read-only. `DELETE /repositories/{key}` answers 202 with a job (#4311), which the client already treats as success.

1.11.0 moved no route and removed no field the provider uses. **516 documented routes against
470 at 1.10.2**, 46 added and none removed. The struct diff's six apparent removals are
relaxations or extractor noise: `CreateRepositoryRequest.is_public` and
`UpdateRepositoryRequest.trusted_gpg_key` became optional, `CreateKeyRequest` lost two
inline comments, and `UpdateCiOidcMappingRequest.allowed_repo_ids` became
`Option<Option<…>>` so `null` now clears it.

One semantic break with no schema change: **a lifecycle policy without a repository is
dormant from migration 233 on, not global.** `applies_to_all` is the new way to say global,
and a global policy deliberately does not reach Remote proxy caches. A policy assigned to a
Remote now reclaims its proxy cache (`no_downloads_days`, `max_age_days` and friends key on
cache time); types that cannot reclaim anything there are refused with 422.

Coverage was re-measured on both axes, scripted as in the 1.8.0 pass. Backend: 277 write
routes, 170 not called by the provider, every one bucketed below. Web UI (`proton-1.10.1`,
the latest web release): 358 SDK functions, 240 used, plus the hand-written `apiFetch`
calls, 196 writes, 112 not called by the provider, all inside the same buckets. Declarative
writes that were uncovered and are now modelled: guest access (`runtime_settings`),
maintenance banners (`system_banner`), the Remote path filter
(`repository_upstream_filter`), the virtual conda allowlist (`repository_allowlist`),
lifecycle assignments (as the whole-set `repository_ids`), the admin password set (now
in place on `user`), and the new fields listed in the CHANGELOG.

1.10.2 moved no route and removed no field. What it changed is strictness: the five
token-mint requests are `deny_unknown_fields`, so sending a field the backend lacks is now a
400 rather than ignored, and webhook reads redact header values. Re-check both on the next
pass: diff the provider's request structs against the backend's, and look for any read that
returns a placeholder instead of the stored value.

1.10 is the first release since 1.8.0 whose route table moves: **457 documented endpoints at
1.9.1, 473 at 1.10.1**, sixteen added and none removed, renamed or retyped. Sixteen fields
also look dropped and none is: two are relaxations (`AuthConfig.admin_break_glass_enabled`
`bool` to `Option<bool>`, `CiTokenRequest.provider_id` gaining `#[serde(default)]`), twelve
belong to `PluginService`/`ArtifactService` or to the WASM plugin payloads
(`WebhookPayload`, `ValidatorResult`) that no client file reads, one is a doc-comment line
the extractor mis-reads as a field, and the last is a real tightening on an endpoint the
provider never calls: `StorageGcRequest.dry_run` lost its default, so
`POST /admin/storage/gc` now requires it.

Three settable things arrived, and all three are now modelled:

- `GET/PUT /admin/settings/token-policy` (#3460), the API token expiration policy, is the
  only declarative endpoint in the sixteen, and is now `token_policy`. Note the pin
  semantics: when `API_TOKEN_EXPIRATION_REQUIRED` is set the `PUT` **409s** rather than
  silently losing to the environment, which is how this differs from the env-first
  `system_settings` fields (see [env-locked settings](#caveats--behavioral-notes-not-schema-breaks)).
- `UpstreamAuthRequest.aws` plus two new `auth_type` values, `aws_ecr` and
  `aws_codeartifact` (#1559). The provider's `OneOf` validator rejected those two at plan
  time, so this was a gap in both halves: the enum and the block.
- `CreateSamlConfigRequest.slug` / `UpdateSamlConfigRequest.slug` (#2583, migration 218),
  the URL-safe alias the public SAML routes accept in place of the config id. It cannot be
  cleared through the update endpoint, only replaced, so the attribute is
  `Optional + Computed`: dropping it from a config keeps the stored value.

The other fourteen routes are the image-build engine (eight), two maintenance backfills,
the external-findings ingest and three PyPI JSON endpoints. One of them reads declarative
and is not: `GET /repositories/{key}/image-builds/settings` has no write path at all,
because `ImageBuildSettings::from_env()` owns the whole block.

141 commits and 121 backend source files since 1.8.0, and essentially none of it is API
shape. The documented route table is **identical** at both tags — 457 endpoints, nothing
added, nothing removed — and the struct diff finds no removal, rename or retype. Eleven
fields look dropped and all eleven are the same field re-declared with `#[serde(default)]`
(`CreateBuildRequest`'s VCS fields, `HelmIndex`, `IndexEntry`,
`BuildArtifactInputPayload.module_name`), which is a relaxation. 1.9.0 and 1.9.1 are a
security and correctness line: existence-hiding 404s on the artifact and `/v2` read paths,
NUL-byte refusal at one shared boundary, bounded archive extraction, generic login-failure
text, and a credential-exchange expiry cap on the Conan and OCI token endpoints. None of
that is declarative configuration.

Exactly one settable thing widened: `POST /projects/{id}/members` accepts
`principal_type = "service_account"` (#3700), which `project_membership` validated away at
plan time. Two other additions need nothing:

- OIDC `admin_group` on create and update (#3420) is persisted as
  `attribute_mapping.admin_group`, and `sso_oidc` already owns `attribute_mapping`
  authoritatively. The backend applies `admin_group` *after* the merge/replace and the
  provider never sends it, so the map stays the single writer.
- `AdminUserResponse.is_service_account` and the matching `GET /users` filter (#3634) are a
  read-only discriminator and a query parameter.

Neither does the existence-hiding 404 work reach the provider: `extract_repo_key` in
`api/middleware/auth.rs` parses package wire-protocol paths (`/npm/…`, `/pypi/…`, `/ext/…`,
`/api/cargo/…`), not `/api/v1/repositories/{key}`, and the exchange cap applies to
`/v2/token` and the Conan authenticate exchange, not to `/auth/login` or
`POST /profile/access-tokens`.

### The 1.8.0 pass, for reference

A much bigger release than 1.7.4 (40 commits, 109 backend source files, ~36k inserted lines)
that is still a drop-in. The mechanical struct diff over `api/handlers/`, `services/` and
`models/` finds **227 added fields and not one removal, rename or retype**, and the enum
diff finds **no dropped variant**. On the route table, exactly one path disappears between
the tags (an alpine signing-key path, a package wire protocol) and 21 appear. So nothing the
provider reads or sends broke.

Two of the new routes are declarative config and are now modelled:
`GET`/`PUT /repositories/{key}/egress-proxy` and `GET`/`PUT /admin/settings/totp-policy`.
The rest of the new surface is proxy-scan visibility (`/security/proxy-scans`,
`/security/proxy-sbom`, `/admin/proxy-scan-verdicts/{digest}`), the TOTP enrollment exchange,
and `/api/cargo` + `/api/helm` client-shape aliases: read-only, imperative, or wire protocol.

What does change is **behavior**, on surface the provider already writes. The proxy severity
gate is the load-bearing one and it is in Caveats below: in 1.8.0 the meaning of
`repository_security.block_on_policy_violation = false` is not what it was. Re-check each
backend bump with the procedure below.

## Versioning & releasing

The provider version matches the Artifact Keeper version it's validated against: tag
`vX.Y.Z` means validated against Artifact Keeper X.Y.Z and equals `ValidatedUpstreamVersion`
(`internal/provider/provider.go`). This release is `v1.13.4`, validated against AK 1.13.4;
consumers pin `~> 1.13.4`. The patch digit is the provider's own and may run ahead of AK, as
it did at `v1.8.2`; note it in the changelog when it happens.

Cutting a release:

1. Run the drift check below. Set `ValidatedUpstreamVersion` and the compatibility table
   to the AK version you validated against, in the same commit.
2. **Grep for stale version pins before tagging**: `grep -rn '~> 1\.' README.md examples/`,
   then `go generate ./...`. `examples/provider/provider.tf` generates `docs/index.md`,
   which is the **Terraform Registry landing page** — the pin there is what users copy.
   Missing it is what caused the 1.8.0/1.8.1 mess below.
3. Tag `v<that version>` and push it. The `release` workflow runs GoReleaser, which builds
   the per-platform archives, `SHA256SUMS`, the GPG signature, and the registry manifest,
   and attaches them to a GitHub release.
4. Verify the chain: workflow green → GitHub release not a draft with all archives +
   `SHA256SUMS` + `.sig` + manifest → registry `/v1/providers/.../versions` lists it → the
   registry's recorded shasum equals the one in `SHA256SUMS` → **open the rendered registry
   page** and read the example. Checking assets and the version list is not enough; the
   1.8.0 bad pin was visible only on the rendered page.
5. First release only: upload the GPG public key to the Terraform Registry and add the
   provider there.

**A published version number is permanently burnt. Never delete and re-tag one.** The
registry binds a version to the checksums it recorded at ingest and keeps that index record
even after you delete the version and let it re-ingest, so a rebuilt artifact fails with
`checksum list has unexpected SHA-256 hash`. You cannot rebuild your way back to the
recorded hash either: the build is not reproducible, because `mod_timestamp` derives from
the commit and, in August 2026, `goreleaser-action` floated on `~> v2` — three builds of one
commit gave three checksums on 2026-08-20. Every action is digest-pinned now, so a rebuild
is closer to reproducible than it was, but do not bet a release on it. A broken release is
fixed by **rolling forward** to the next
patch, which is also HashiCorp's own guidance. `1.8.0` and `1.8.1` were lost this way;
`1.8.2` is the first usable 1.8 release. `~> 1.8.0` resolves to it, so only an exact
`= 1.8.0` pin stays broken.

## Resource → backend map

Use this to locate the structs to diff on a version bump. Struct names are the
Rust names (provider Go names differ where noted).

| Resource | Endpoints | Backend file(s) | Structs |
|---|---|---|---|
| `repository` | `POST /repositories`, `GET/PATCH/DELETE /repositories/{key}` | `handlers/repositories.rs` | `RepositoryResponse`, `CreateRepositoryRequest`, `UpdateRepositoryRequest` |
| `api_token` | `POST/GET /profile/access-tokens`, `DELETE …/{id}` | `handlers/profile.rs`, `handlers/users.rs`, `services/auth_service.rs` | `CreateAccessTokenRequest`, `ApiTokenResponse`, `ApiTokenCreatedResponse`, `ApiTokenListResponse` (`{items:[…]}`) |
| `peer` | `POST /peers`, `GET/DELETE /peers/{id}` (no update) | `handlers/peers.rs` | `PeerInstanceResponse`, `RegisterPeerRequest` |
| `migration_source` | `POST /migrations/connections`, `GET/DELETE …/{id}` | `handlers/migration.rs` | `ConnectionResponse`, `CreateConnectionRequest`, `ConnectionCredentials` |
| `migration_job` | `POST /migrations`, `GET/DELETE …/{id}` (creates a pending job only; start/pause/cancel are imperative, not modeled) | `handlers/migration.rs` | `MigrationJobResponse`, `CreateMigrationRequest`, `MigrationConfig` |
| `plugin` | `POST /plugins/install/git`, `POST /plugins/install/zip` (multipart field `file`), `GET/DELETE …/{id}`, `POST …/{id}/enable`\|`disable`\|`config` (local installs and reload not modelled, the backend refuses to reload a zip plugin and the runtime never reads the stored config, so a config change needs no reload) | `handlers/plugins.rs` | `PluginResponse`, `InstallFromGitRequest`, `PluginInstallResponse`, `UpdatePluginConfigRequest` |
| `repository_security` | `GET/PUT /repositories/{key}/security` (per-repo scan config; upsert, no delete) | `handlers/security.rs`, `services/scan_config_service.rs` | `RepoSecurityResponse`/`ScanConfigResponse`, `UpsertScanConfigRequest` |
| `repository_cache_ttl` | `GET/PUT /repositories/{key}/cache-ttl` | `handlers/repositories.rs` | `CacheTtlResponse`, `SetCacheTtlRequest` |
| `repository_npm_scope_policy` | `GET/PUT /repositories/{key}/npm-scope-policy` | `handlers/repositories.rs` | `NpmScopePolicyResponse`, `SetNpmScopePolicyRequest` |
| `repository_routing_rules` | `GET/POST/DELETE /repositories/{key}/routing-rules` (POST replaces the ordered list) | `handlers/repositories.rs`, `services/routing_rules.rs` | `RoutingRulesResponse`, `SetRoutingRulesRequest`, `RoutingRule` |
| `repository_pypi_track` | `GET /…/pypi-tracks`, `PUT/DELETE /…/pypi-tracks/{project}` (per project) | `handlers/repositories.rs` | `PypiTrackResponse`, `PypiTracksListResponse`, `PypiTrackRequest` |
| `repository_upstream_auth` | `PUT /repositories/{key}/upstream-auth` (write-only, no GET) | `handlers/repositories.rs` | `UpstreamAuthRequest` |
| `repository_egress_proxy` | `GET/PUT /repositories/{key}/egress-proxy` (remote repos only; `proxy_url` reads back redacted) | `handlers/repositories.rs`, `services/egress_proxy.rs` | `EgressProxyRequest`, `EgressProxyResponse`, `EgressProxyMode` |
| `totp_policy` | `GET/PUT /admin/settings/totp-policy` | `handlers/admin.rs`, `services/totp_policy.rs` | `TotpPolicyResponse`, `UpdateTotpPolicyRequest`, `TotpPolicy` |
| `token_policy` | `GET/PUT /admin/settings/token-policy` | `handlers/admin.rs`, `services/token_expiry_policy.rs` | `TokenPolicyResponse`, `UpdateTokenPolicyRequest`, `ApiTokenExpiryPolicy` |
| `repository_release_target` | `GET/PUT /promotion/repositories/{key}/release-target` | `handlers/promotion.rs` | `ReleaseTargetResponse`, `SetReleaseTargetRequest` |
| `sso_oidc` | `POST /admin/sso/oidc`, `GET/PUT/DELETE …/{id}` | `handlers/sso_admin.rs` (routes), `services/auth_config_service.rs` (structs) | `OidcConfigResponse`, `Create/UpdateOidcConfigRequest` |
| `sso_ldap` | `POST /admin/sso/ldap`, `GET/PUT/DELETE …/{id}` | same as OIDC | `LdapConfigResponse`, `Create/UpdateLdapConfigRequest` |
| `sso_saml` | `POST /admin/sso/saml`, `GET/PUT/DELETE …/{id}` | same as OIDC | `SamlConfigResponse`, `Create/UpdateSamlConfigRequest` |
| `user` | `POST /users`, `GET/PATCH/DELETE /users/{id}` | `handlers/users.rs` | `AdminUserResponse`, `CreateUserRequest`, `UpdateUserRequest`, `CreateUserResponse` |
| `service_account` | `POST /service-accounts`, `GET/PATCH/DELETE /service-accounts/{id}`; `is_admin` via `GET/PATCH /users/{id}` (the service-account structs lack it) | `handlers/service_accounts.rs`, `handlers/users.rs` | `ServiceAccountResponse`, `CreateServiceAccountRequest`, `UpdateServiceAccountRequest`, `AdminUserResponse`, `UpdateUserRequest` |
| `group` | `POST /groups`, `GET/PUT/DELETE /groups/{id}` | `handlers/groups.rs` | `GroupResponse`, `CreateGroupRequest` (used for POST **and** PUT) |
| `permission` | `POST /permissions`, `GET/PUT/DELETE /permissions/{id}` | `handlers/permissions.rs`, `services/permission_service.rs` | `PermissionResponse`, `CreatePermissionRequest` (POST **and** PUT) |
| `peer_instance_label` | `GET /peers/{id}/labels`, `POST`\|`DELETE …/{label_key}` (one resource per label; the whole-set `PUT` is not used) | `handlers/peer_instance_labels.rs` | `PeerLabelResponse`, `AddPeerLabelRequest` |
| `user_api_token` | `POST/GET /users/{id}/tokens`, `DELETE …/{token_id}` (admin can mint for another user) | `handlers/users.rs` | `CreateUserApiTokenRequest`, `ApiTokenResponse`, `ApiTokenCreatedResponse` |
| `age_gate` | `GET/PUT /repositories/{key}/age-gate` | `handlers/age_gate.rs`, `services/age_gate_service.rs` | `AgeGateConfigResponse`, `UpdateAgeGateConfigRequest`, `AgeGateMode` |
| (auth) | `POST /auth/login` | `handlers/auth.rs` | `LoginRequest`, `LoginResponse` |

The 29 resources added after the baseline aren't all listed here. Most map 1:1 to a
same-named backend handler (`handlers/<name>.rs`); a few share one (e.g.
`group_membership`→`groups`, `service_account_token`→`service_accounts`,
`system_settings`/`telemetry_settings`→admin settings). To find a resource's endpoints
and structs, open its `internal/client/<name>.go` (it names the exact paths), then diff
that handler on a bump.

## How to re-check drift on a version bump

When the backend moves to a new tag (say `v1.11.0`), verify the provider before
declaring compatibility. `PREV` = the tag in "Validated against" above (`v1.11.0`).

Fastest first pass, and the one that actually caught both the 1.7.1 and 1.7.4 deltas: diff every
serializable struct between the two tags, rather than reading handlers one by one. Extract
`pub struct X { … }` field lists from `api/handlers/`, `services/` and `models/` at both
tags, sort, and diff. Additions are safe; a removal, rename or retype of a field the
provider reads or sends is the breaking set.

```sh
BK=~/git/github.com/artifact-keeper/artifact-keeper
git -C "$BK" fetch --tags

# 1. Did any consumed route move? (path + HTTP method)
git -C "$BK" diff v1.9.1 v1.10.1 -- backend/src/api/routes.rs

# 2. Diff each consumed struct. Repeat per row in the map above.
git -C "$BK" diff v1.9.1 v1.10.1 -- backend/src/api/handlers/repositories.rs
git -C "$BK" diff v1.9.1 v1.10.1 -- backend/src/api/handlers/peers.rs
# … etc. Inspect a struct at the new tag with:
git -C "$BK" grep -n 'struct RepositoryResponse' v1.10.1
```

`routes.rs` alone is not the whole route table: most paths are declared in the per-handler
`router()` functions it nests, and a handler can be mounted at more than one prefix. The
1.8.0 pass built the full table instead, from the `#[utoipa::path(...)]` annotations (they
carry `context_path`, so the path is complete) plus the `.route(...)` registrations that
carry no annotation. Worth redoing that way on a big jump: it is what surfaced
`/repositories/{key}/egress-proxy` and `/admin/settings/totp-policy`, neither of which shows
up in a `routes.rs` diff.

Both extractions are worth scripting rather than eyeballing; 1.9.1 took about a minute that
way over 141 commits. `git archive <tag> backend/src | tar -x -C <dir>` both trees, then run
two throwaway Python passes over them and `comm` the sorted output: one regexing
`pub struct X { … }` / `pub enum X { … }` into `name :: field: type` lines (fold the
`#[serde(rename = "…")]` target and a `[default]` marker into the line, skip `serde(skip)`),
one regexing `#[utoipa::path(...)]` into `METHOD context_path+path`. **Read the removals as
pairs**: a field that shows up on both sides of the diff, once bare and once `[default]`,
gained `#[serde(default)]` and is a relaxation, not a removal. That accounted for all eleven
apparent removals in 1.9.1.

Also worth doing on a big jump, and what the 1.8.0 pass used to confirm coverage rather than
just compatibility: extract every JSON field name from `internal/client/*.go` and every field
of every `Deserialize` request struct in the backend, then diff. A request field that appears
in no client file is either an unmodelled input or a deliberate scope decision, and either way
it should be one of the two, not an oversight.

**What counts as breaking** (needs a provider change), for a field the provider
sends or reads:

- a response field the provider reads is **removed or renamed** → Read/state breaks;
- a response field's **type changed** (e.g. `String`→`i64`, `Option<T>`→`T`);
- a **new required** request field (bare, no `#[serde(default)]`) → Create/Update 400s;
- a route path/method changed.

**Non-breaking** (safe to ignore, optionally worth exposing later): new response
fields, new `Option` request fields, widened enums.

For a big jump, fan the per-row diffs out across parallel workers.

## Caveats / behavioral notes (not schema breaks)

- **Permissions validate the principal at write time (added after v1.2.0).**
  The server `400`s if `principal_type` isn't `user`/`group`/`service_account`,
  or if `principal_id` doesn't exist as that type. The type values are enforced
  client-side too (a `OneOf` validator on `principal_type`), so a bad type fails
  at plan time. The existence check can't happen client-side: referencing a
  managed `artifactkeeper_user`/`_group` gets the apply order right, but a
  hardcoded or stale `principal_id` will 400 at apply.
- **Admin-gated token scopes.** Non-admin callers can't mint `promote:artifacts`
  or `trigger:sync`. The profile create path does not otherwise validate scope
  names (only count ≤50, length ≤256).
- **SSO vs local login.** When any SSO provider is enabled, non-admin local
  username/password login is refused. Use a token or an admin account for the
  provider credentials. (Pre-existing since v1.2.0.)
- **Peers report `offline`** until the backend receives heartbeats; there is no
  heartbeat emitter upstream yet. `status` drift is expected.
- **api_token Read treats expired-but-listed tokens as gone** (the list endpoint
  filters only `revoked_at IS NULL`). See the doc comment in
  `internal/client/api_token.go` and `api_token_test.go`.
- **Migration is admin-only (1.7.0, #2603).** The `/migrations` nest moved from
  `auth_middleware` to `admin_middleware`, so `migration_source` and
  `migration_job` now need a global-admin token. Schemas are unchanged; a
  non-admin token that worked in 1.6.x now 403s on these two resources.
- **Per-repo config writes need repo-admin (1.7.0).** `update_repo_security`,
  `set_routing_rules`/`delete_routing_rules`, `put_pypi_track`/`delete_pypi_track`
  and `set_upstream_auth` now call `require_repo_admin` in addition to
  `require_repo_write_access`; repo `write` no longer suffices. No effect for a
  global-admin or repo-admin token (the usual IaC posture).
- **Token scope vocabulary enforced at mint (1.7.0, #2996).** `generate_api_token`
  now runs `validate_scopes_pure`, so `api_token`/`service_account_token` reject
  non-canonical scopes (bare `read`/`write`/…) that 1.6.x accepted. The provider
  validates the same list client-side (`tokenScopes` in `api_token_resource.go`),
  so a bad scope fails at plan time. The omitted-scopes default is now
  `read:artifacts`.
- **Age gate: `mode` and the (format, mode) enforcement check (1.7.1, #2264).** `mode` picks
  the timestamp the age is measured from: `upstream_publish_time` (server default, trusts the
  registry) or `first_seen` (local first sighting; unbackdatable, but treats any newly-cached
  version as new). Omitting it keeps the repository's current mode, so pre-mode clients that
  PUT `{enabled, min_age_days}` stay valid. **Enabling** the gate now 400s when the format
  can't enforce that mode: npm and pypi support both modes, go supports `first_seen` only;
  disabling is always allowed. 1.7.1 is also where the gate started actually being enforced
  on npm/PyPI/Go proxy downloads (a `451` below `min_age_days`), so turning it on is now
  load-bearing rather than declarative-only.
- **group_membership can't manage SSO-owned groups (1.7.0, #2874).** Add/remove
  members 409s when the group has an `external_source` (`oidc`/`saml`/`ldap`). The
  new computed `group.external_source` attribute surfaces the owner; only local
  groups are membership-manageable from Terraform.
- **The permissions API is admin-only (1.7.3, #3229).** `GET /permissions`,
  `GET /permissions/{id}` and `DELETE /permissions/{id}` gained `require_admin()`, joining the
  writes that already had it, so `artifactkeeper_permission` now needs a global-admin token for
  Read and Delete as well as Create/Update. A non-admin token that worked on 1.7.1 gets `403`.
  No schema change; the reads previously extracted no auth at all, which is what the fix closes.
- **Docker Hub pull-through ignores upstream credentials (1.7.4, GHSA-78h6-3wp8-2542).**
  Credentialed Docker Hub pull-through now authenticates anonymously. Setting
  `repository_upstream_auth` on a Docker Hub proxy no longer lifts its rate limits, and the
  advisory asks for those credentials to be rotated. The resource still writes them; the backend
  just doesn't use them on that path.
- **npm scope policy accepts an inactive payload on non-remote repos (1.7.3, #3304).** A
  relaxation: `repository_npm_scope_policy` create/update on a hosted or virtual repository no
  longer 400s on an inactive payload.
- **The proxy severity gate reinterprets `block_on_policy_violation` (1.8.0, #3243/#3246).**
  The biggest behavioral change in this release, on a field `repository_security` already
  writes, with no schema change to warn you. 1.8.0 adds an inline gate on proxy/OCI pulls
  and derives it from the existing pair: `block_on_policy_violation = true` means
  "enforce `severity_threshold`", and `false` means **block on any finding**, because
  upstream reads the flag as an opt-in to *thresholding* rather than to *blocking*. A repo
  with `scan_on_proxy = true` and the flag off therefore starts refusing proxied artifacts
  on upgrade day, off a Terraform config that did not change. An absent scan-config row is
  read the same way, which reaches virtual repositories that never had a row of their own.
  Audit `scan_on_proxy` before upgrading, and set `block_on_policy_violation = true` with an
  explicit `severity_threshold` wherever the gate should discriminate rather than block all.
- **A TOTP policy makes username/password provider auth stop working (1.8.0, #2805).**
  With `totp_policy` set to anything but `disabled`, `POST /auth/login` for a covered local
  account returns **200 with an empty `access_token`** and an enrollment or challenge ticket
  instead of a session. The client turns that into a named error rather than a confusing
  401 later (`internal/client/auth.go`), but the fix is to configure the provider with
  `ARTIFACT_KEEPER_TOKEN`. Tokens, service accounts and package-client basic auth are exempt
  from the policy by design, so a token-authenticated provider is unaffected.
- **CSRF middleware on the whole `/api/v1` nest (1.8.0, #3065).** State-changing requests
  authenticated by the **session cookie** must carry `X-Requested-With`. The provider is
  exempt on both paths it uses: `violates_csrf_contract` requires a cookie credential *and*
  a browser-shaped request, so a Bearer/API-token call never matches, and neither does
  `POST /auth/login`, which carries no cookie at all. No provider change needed; noted
  because a 403 mentioning CSRF from any other client is this layer.
- **The global request timeout no longer covers artifact byte transfers (1.8.0, #3263).**
  `GLOBAL_REQUEST_TIMEOUT_SECS` used to abort slow uploads mid-body, turning a duration cap
  into a size cap. Upload/download routes are now exempt. The provider moves no artifact
  bytes, so this is upgrade-note context, not a provider concern.
- **`repository_cache_ttl` reads back 300 where it read 86400 (1.9.1, #3721).** With no stored
  override the endpoint reported a 24-hour default while the proxy applied the cache
  classifier's 5-minute mutable-path default; it now reports what the proxy applies. Caching
  behavior is unchanged. A repository this resource manages has a stored row and is
  unaffected; the new value appears when you import or refresh one that never had an override.
- **The first-boot setup gate blocks `POST /profile/password` (1.9.1, #3740).** Rotating the
  bootstrap admin's password is the thing that unlocks the API, and only
  `POST /users/{id}/password` is reachable while the gate is armed. Relevant to the
  acceptance stack, not to a running instance; `docker-compose.test.yml` carries the sequence.
- **Project members can be service accounts (1.9.1, #3700).** The read plane had resolved
  `service_account` grants on a `project` target since 1.6.0 while the write plane refused
  them, so managing access by project left a service account with no grant channel and every
  push denied. `project_membership` no longer validates the value away. The type/id
  correspondence check is unchanged, so a mistyped principal is still a 400.
- **Storage totals change basis (1.7.3, #3134, #3249).** `total_storage_bytes` now sums the usage
  ledger, folding in OCI blob and proxy-cached bytes. Display-only, and the provider doesn't read
  it, but quota-adjacent dashboards step up on upgrade day. Quota admission is unchanged, so no
  repository managed by `artifactkeeper_repository` becomes over-quota as a result.

## Capability gaps (backend offers, provider doesn't model)

Not bugs; scope decisions. Current as of the 1.13.4 pass (**69 resources + 15 data sources**).
The backend has ~90 handler modules; most are package wire protocols or imperative
actions that aren't IaC. Every whole-object endpoint is modelled, the per-repository
sub-config endpoints have `repository_*` resources (`repository_security`,
`repository_cache_ttl`, `repository_npm_scope_policy`, `repository_routing_rules`,
`repository_pypi_track`, `repository_upstream_auth`, `repository_egress_proxy`,
`repository_release_target`), and the v1.7.1 pass closed the last two API-only gaps.

The 1.10.1 pass re-measured all three axes from scratch (scripts: `#[utoipa::path]`
extraction for the route table, `pub struct` field extraction for the shapes, SDK symbol
resolution for the UI). All three come back clean once `token_policy`, the `aws` block and
`sso_saml.slug` are in:

- **Endpoints.** 473 documented routes at v1.10.1 (467 under `/api/v1`, three health probes
  and three PyPI JSON routes outside it) against 166 calls in `internal/client/*.go`. The
  sixteen routes 1.10 adds bucket as: the token-policy pair (modelled), eight image-build
  routes, two maintenance backfills, one external-findings ingest and three PyPI JSON
  endpoints. Nothing declarative is left over.
- **The web UI.** Resolving the 245 `@artifact-keeper/sdk` symbols the app imports against
  `sdk.gen.ts` gives 225 endpoints, 121 of them writes, and 64 of those the provider does
  not call. Every one is an imperative action (execute, preview, start/pause/resume/cancel,
  promote, trigger, test, redeliver, rotate, revoke, acknowledge, suppress, approve/reject
  a queue row), an enable/disable toggle the provider performs through the object's own
  `enabled` field (`PATCH /admin/sso/*/toggle`, `POST /webhooks/{id}/enable`,
  `POST /formats/{key}/enable`, `POST /sync-policies/{id}/toggle`), an auth/session/TOTP
  flow, artifact/build/SBOM/upload data, or the incremental variant of a whole-set write
  (`POST`/`DELETE /repositories/{key}/members`). Its 71 hand-written `apiFetch` calls (33
  writes) add nothing new: the admin token-expiry card was the one configuration page with
  no Terraform equivalent, and `token_policy` is it. The admin rate-limit page still calls
  `GET /admin/rate-limits` and `GET/POST/DELETE /admin/rate-limits/exemptions`, which **do
  not exist** in the backend at v1.10.1 either; exemptions remain env-only
  (`RATE_LIMIT_EXEMPT_*`).
- **Fields.** Three settable things arrived in 1.10 and all three are modelled: the token
  policy object, `UpstreamAuthRequest.aws` with the two `aws_*` auth types, and the SAML
  `slug`. `ImageBuildSettings` looks like a fourth and is not: it is built by
  `ImageBuildSettings::from_env()` and has no write path.

The 1.9.1 pass measured the same three axes and also came back clean:

- **Endpoints.** 457 documented routes on upstream v1.9.1 — 454 under `/api/v1`, 3 outside
  — against the 164 calls extracted from `internal/client/*.go`. 296 `/api/v1` endpoints go
  uncalled and 145 of those are writes; every one is an imperative action, an auth/session/
  TOTP flow, artifact/build/SBOM/upload data, a monitoring read, a collection `GET` the
  provider addresses by id, the incremental variant of a whole-set write, or an
  enable/disable toggle the provider performs through the object's own `enabled` field
  (`PATCH /admin/sso/*/toggle`, `POST /webhooks/{id}/enable`, `POST /formats/{key}/enable`,
  `POST /sync-policies/{id}/toggle`). Nothing declarative is left over.
- **The web UI.** Resolving the 245 `@artifact-keeper/sdk` symbols the app imports against
  the SDK's generated `sdk.gen.ts`, plus its 53 hand-written `apiFetch` paths, gives every
  endpoint the UI can reach. 71 of its writes are ones the provider doesn't call, and they
  fall in the same buckets — nothing the UI can *configure* is missing from Terraform. The
  one thing that stands out is unchanged since 1.7.4: the admin rate-limit page
  (`GET /admin/rate-limits`, `GET/POST/DELETE /admin/rate-limits/exemptions`) calls
  endpoints that **do not exist** in the backend at v1.9.1 either. Exemptions remain
  env-only (`RATE_LIMIT_EXEMPT_*`).
- **Fields.** Of the 125 structs a `#[utoipa::path(request_body = …)]` names at v1.9.1, 44
  carry at least one field no `json:` tag in `internal/client/` mentions. Each is an
  imperative body, an upload/transfer/build payload, a TOTP or password exchange, a
  whole-set label write, or one of the single-owner duplicates below.

The v1.8.0 pass measured the same thing a different way. Every one of the **455 documented
endpoints on upstream v1.8.0** was put in a bucket, with the requirement that nothing be left
over:

| | | | |
|---|---|---|---|
| Modelled | 157 | Artifact / build / SBOM data | 117 |
| Package wire protocols | *(mounted outside `/api/v1`)* | Monitoring & read-only | 59 |
| Imperative actions | 49 | Auth, session & TOTP flows | 21 |
| Collection `GET`s (provider addresses by id) | 19 | Scope decisions, listed below | 19 |
| Incremental variant of a whole-set write | 11 | Health probes | 3 |
| **Unclassified** | **0** | | |

The same was done for **configuration**: all 143 `Deserialize` request structs on upstream
v1.8.0 were field-diffed against every `json:` tag in `internal/client/`. 53 structs carry a
field the client never sends, and each one falls in a bucket above (imperative bodies, P2P
transfer, build/upload payloads, whole-set label writes) or in the two lists below. Nothing
settable is unaccounted for.

One false positive to know about when redoing this: the extractor reads Rust field names, so
`InstallFromGitRequest.git_ref` looks missing when the provider does send it — the field is
`#[serde(rename = "ref")]`. Check the serde attribute before believing a hit.

**Closed in v1.13.4:** webhook secret rotation (server-generated secrets only, `rotate-secret` takes no body), signing key rotate and revoke, MCP catalog pins, namespace proof verification, zip plugin installs, per-member virtual repository and lifecycle assignment resources, and the reference and public-key data sources. The 1.13.4 route inventory (`backend/src/api/route_inventory.txt`, identical to 1.13.3) has 327 write routes under `/api/v1`. The ones the client does not call are runtime actions, data plane, auth flows, toggles and whole-set variants covered by another write, plus these configuration areas: name-level MCP catalog decisions and bulk decisions (review queue on catalog row ids), `POST /admin/config/import` (competes with Terraform), `POST /plugins/install/local` (a path on the server's disk) and plugin `reload` (refused for zip and local installs). Security reviewer grants and package exceptions wait for backend PRs not in 1.13.4, SMTP, rate limits, storage backends and Dependency-Track stay env-only. Web `main` (`6e0dfbd`) has no admin page past these

**Closed in v1.11.0:** `runtime_settings`, `system_banner`, `repository_upstream_filter`,
`repository_allowlist`; lifecycle `applies_to_all`/`repository_ids`/`composite`; repository
`visibility`, `repodata_depth`, `oci_trusted_bearer_realms`,
`npm_virtual_isolate_hosted_names`, `virtual_metadata_partial`; permission `allowed_cidrs`
and the `anonymous` principal; webhook `signing_mode`; GPG `ed25519` keys; security policy
`predicates`; CI OIDC `key_source`/`static_jwks`/`group_binding_ids`; and the in-place admin
password change the UI offers, which `user` used to model as a replacement. Still
imperative and out of scope: approvals and exception reviews, quarantine and curation
decisions on individual packages, backup/GC/scrub/reindex/lifecycle runs, trash restore,
bundle export/import, migration start/pause/resume, signing key rotate/revoke, webhook
test/redeliver/rotate-secret, finding acknowledgements, uploads and builds. The UI's
rate-limit exemption page still calls endpoints the backend does not have.

**Closed in v1.10.1:** `token_policy` (the only declarative endpoint 1.10 adds), the
`aws_ecr`/`aws_codeartifact` auth types and their `aws` settings block on
`repository_upstream_auth`, and `sso_saml.slug`. Nothing settable is left unmodelled.

**Closed in v1.9.1:** nothing was open. 1.9.1 adds no endpoint and one settable value,
`project_membership.principal_type = "service_account"`, which was a client-side validator
too narrow for the backend rather than an unmodelled field.

**Closed in v1.8.0:** `repository_egress_proxy` and `totp_policy`, the only two declarative
endpoints 1.8.0 added.

**Closed in v1.7.4:** `migration_job.repo_mappings`, the only settable field 1.7.3 added.

**`peer_network_profile` works from Artifact Keeper 1.11.7** (#4884 mounted the missing `/:id`), covered live by `TestAccV11110Surface`.

**Deliberately unmodelled settable fields.** `RegisterPeerRequest.sync_filter` is write-only
in practice: `PeerInstanceResponse` doesn't return it and peers have no `PATCH`, so it could
only ever be set at create and never refreshed or drift-checked. `CreateFormatHandler`'s
`extensions`/`plugin_id`/`priority` belong to *creating* a custom format handler via
`POST /formats`; `format_handler` deliberately only enables and disables the handlers the
backend seeds.

**Closed in v1.7.1:** `age_gate.mode`; `peer_instance_label` (peer key/value labels, which
`sync_policy` match rules consume); `user_api_token` (admin minting a token for another
user via `POST /users/{id}/tokens`); and the `user`/`group` data sources now look up by
`username`/`name` instead of requiring a UUID you'd have to find first, joined by a new
`project` data source keyed on `key`.

**Closed in v1.7.0:** repository `quarantine_enabled`/`quarantine_duration_minutes`,
`curation_enabled`/`curation_default_action`/`curation_allow_unverified`, and the nested
`debian` proxy filter; the SSO `allow_legacy_rsa_keys` (OIDC),
`insecure_skip_verify`/`ca_certificate` (LDAP), `use_absolute_acs_url`/`map_groups_to_groups`
(SAML) fields; `group_membership` now reads all members (paged); typed `curation_rule`
(`rule_type`/`config`/`scope`).

**Intentional single-owner duplicates.** A few settings exist on both the repository object
and a dedicated resource; the sub-resource owns them, so they are deliberately not on
`artifactkeeper_repository`: create-time `upstream_username`/`upstream_password` (owned by
`repository_upstream_auth`), `npm_allowed_scopes`/`npm_allow_unscoped` (owned by
`repository_npm_scope_policy`), `release_repository_key` (owned by
`repository_release_target`), and `age_gate_mode` (owned by `age_gate`).
`npm_allowed_name_patterns`, which no sub-resource covers, *is* on the repository object.
`CreateRepositoryRequest.member_repos` is the same shape: a create-time shortcut for a
virtual repository's members, where `repository.members` writes the authoritative whole set
through `PUT /repositories/{key}/members` instead. Sending both would give create and
update two different owners for one list.

**Correctly excluded (not IaC):** imperative actions (approval, quarantine, plugin
install, promotion/migration runs, cache invalidation, per-repo and global storage GC,
backup runs, CI token exchange), read-only/monitoring endpoints (`/admin/stats`,
`/analytics/*`, `/system/config`, `/admin/storage-backends`, `/admin/audit`), artifact- and
build-scoped records that CI produces rather than Terraform (`/builds`, `/sbom`,
`/artifacts/{id}/labels`, Dependency-Track finding analysis), package wire protocols, and
SMTP (env-configured; the UI's SMTP tab is display-and-test only, there is no save
endpoint, as its own source comments note).

**Cross-checked against the web UI.** Resolving every `@artifact-keeper/sdk` symbol
`artifact-keeper-web` imports (plus its hand-written `apiFetch` calls) gives 314 endpoints the
UI actually calls. Every write among them that the provider doesn't model is an imperative
action (execute, cancel, approve, promote, test, trigger, rotate, revoke, suppress,
redeliver), artifact/build/SBOM data, or the auth and upload flows. Three things fell out of
that diff and none is a provider gap:

- The admin rate-limit page (`src/lib/api/rate-limits.ts`: `GET /admin/rate-limits`,
  `GET/POST/DELETE /admin/rate-limits/exemptions`) still calls backend endpoints that
  **do not exist**, in 1.9.1 as in 1.8.0 and 1.7.4 — rate-limit exemptions remain env-only
  (`RATE_LIMIT_EXEMPT_*`). Nothing to model until the backend side lands (web #270 /
  backend #680).
- The UI calls `POST /quality/gates/{id}` and `POST /service-accounts/{id}`; the backend
  serves `PUT` and `PATCH` on those. The provider uses the verbs that exist.
- The UI uses the incremental sub-resource endpoints (`POST`/`DELETE
  /repositories/{key}/members/{member_key}`, the per-label routes) where the provider uses
  the whole-set `PUT`. Deliberate: a set-valued attribute in Terraform wants one authoritative
  write, not a diff replayed as N calls.

Don't advertise these as "coming soon" in the README. Document what's implemented,
and add the resource in the same change that lists it.

## Build / test / local run

```sh
go build ./...
go vet ./...
go test ./...        # unit tests only; acceptance tests gate on a live instance + env var
go generate ./...    # regenerate docs/ from schema + examples (tfplugindocs)

# Run against a locally built binary via dev_overrides in ~/.terraformrc:
#   provider_installation { dev_overrides { "nicola-preda/artifact-keeper" = "<GOBIN>" } direct {} }
```

`docs/` is generated from the schema descriptions and the files under `examples/`:
edit those and run `go generate ./...`; don't hand-edit `docs/`.

## Acceptance tests

`docker-compose.test.yml` boots a minimal 1.13.4 backend (Postgres + OpenSearch + the
pinned backend image; `ADMIN_PASSWORD=admin`, `JWT_SECRET` must be ≥32 chars). Run:

```sh
docker compose -f docker-compose.test.yml up -d
# First boot: admin is admin/admin and must rotate the password before the API
# unlocks, and only POST /users/{id}/password gets through the setup gate — the
# profile endpoint answers SETUP_REQUIRED. Take the admin's id from the `sub` claim
# of the admin/admin login, rotate, then mint an API token with scopes ["*"] and use
# it; token auth avoids the login rate limiter (10 / 15 min per user+IP), which the
# many per-step logins otherwise trip.

TF_ACC=1 \
  ARTIFACT_KEEPER_ENDPOINT=http://localhost:8080 \
  ARTIFACT_KEEPER_TOKEN=<admin token> \
  TF_ACC_TERRAFORM_PATH="$(command -v tofu)" \
  TF_ACC_PROVIDER_HOST=registry.opentofu.org \
  TF_ACC_PROVIDER_NAMESPACE=hashicorp \
  go test ./internal/provider -run TestAcc -v

docker compose -f docker-compose.test.yml down -v
```

`TF_ACC_PROVIDER_HOST`/`TF_ACC_PROVIDER_NAMESPACE` are **required under OpenTofu**:
without them terraform-plugin-testing registers the provider under the legacy `-`
namespace on `registry.terraform.io`, which `tofu` rejects.

The suite was run live against the 1.9.1 image on 2026-09-14: **14 pass, 0 fail**. The one
thing 1.9.1 changes is covered: the smoke test grants a project membership to
`artifactkeeper_service_account.ci`, which 1.8.0 would have refused. A test whose endpoint
arrived in a later release can skip
itself rather than fail against an older instance, via `testAccSkipIfEndpointMissing` in
`provider_test.go` (probe with a method a *sibling* route can't answer, see the comment
there). `totp_policy` only asserts the `disabled` value on purpose: tightening the policy
demands the calling admin already have TOTP enrolled, which the test admin deliberately
doesn't.

Running it live is worth the trouble rather than trusting a source read: it is what caught
the egress-proxy apply failing with "provider produced inconsistent result after apply",
because the backend normalises `http://host:3128` to `http://host:3128/` on read-back.

The suite exercises the great majority
of resources. The smoke/prereq tests create the full post-baseline set alongside
`repository`/`user`/`group`/`permission` and the data sources, including the v1.7.1
additions: `age_gate` sets `mode = "first_seen"` on an npm remote (exercising the
(format, mode) enforcement path), and `user_api_token` mints a token for the test user.
`migration_job` (and, via it, `migration_source`) are covered too:
`TestAccMigrationJobResource` creates a connection and a pending job, since neither needs a
reachable source, and sets `repo_mappings` so the v1.7.4 addition is exercised on the wire
(verified separately by hand: the job response echoes the stored map back). The client
deliberately doesn't model the response's `config` object, so no configured input is
recoverable on import; `repo_mappings` therefore sits in that test's
`ImportStateVerifyIgnore` alongside the rest of them.
Only `peer` (and therefore `peer_instance_label`), `sso_*`, `plugin`, and
actually *running* a migration (start / test-connection) sit outside it; they need external
systems (a reachable peer, an IdP, an installable WASM plugin git repo, a live source
registry) to exercise. `plugin` is source-verified against 1.8.0 (every endpoint, field, and
the `active` status string checked against `handlers/plugins.rs`) plus unit-tested, but has
not had a live end-to-end apply. `TestAccPluginZip` (1.13.4) proves the zip upload reaches the
server's package validation, a real install needs a WASM component built against the server's
WIT (the example plugin's released zips predate it and are refused); `peer_instance_label` is source-verified the same way
against `handlers/peer_instance_labels.rs`.

## Client behavior

The client retries `429`/`503` honoring `Retry-After` (the backend sheds load under
concurrency), and sends `User-Agent: terraform-provider-artifact-keeper/<version>`.
