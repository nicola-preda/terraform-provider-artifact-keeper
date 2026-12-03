package provider

import (
	"fmt"
	"os"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// TestAccV1124Surface covers what the 1.12.4 coverage pass added: the
// repository fields (repodata mode, virtual member fallback, curation source,
// the MCP settings) and the per-repository and SSO resources. Each value is
// created, changed in place, then imported
func TestAccV1124Surface(t *testing.T) {
	if os.Getenv("TF_ACC") == "" {
		t.Skip("acceptance test; set TF_ACC to run")
	}
	testAccPreCheck(t)
	testAccSkipIfEndpointMissing(t, "GET", "/admin/mcp/namespace-proofs")

	config := func(first bool) string {
		pick := func(a, b string) string {
			if first {
				return a
			}
			return b
		}
		return `
provider "artifactkeeper" {}

resource "artifactkeeper_repository" "rpm" {
  key           = "tf-acc-1124-rpm"
  name          = "tf-acc-1124-rpm"
  format        = "rpm"
  repo_type     = "local"
  repodata_mode = "` + pick("on_request", "precomputed") + `"
}

resource "artifactkeeper_repository" "local" {
  key       = "tf-acc-1124-local"
  name      = "tf-acc-1124-local"
  format    = "generic"
  repo_type = "local"
}

resource "artifactkeeper_repository" "virtual" {
  key                     = "tf-acc-1124-virtual"
  name                    = "tf-acc-1124-virtual"
  format                  = "generic"
  repo_type               = "virtual"
  members                 = [artifactkeeper_repository.local.key]
  virtual_member_fallback = "` + pick("strict", "available") + `"
}

resource "artifactkeeper_repository" "npm_remote" {
  key          = "tf-acc-1124-npm-remote"
  name         = "tf-acc-1124-npm-remote"
  format       = "npm"
  repo_type    = "remote"
  upstream_url = "https://registry.npmjs.org"
}

resource "artifactkeeper_repository" "npm_local" {
  key       = "tf-acc-1124-npm-local"
  name      = "tf-acc-1124-npm-local"
  format    = "npm"
  repo_type = "local"
}

resource "artifactkeeper_repository" "npm_staging" {
  key       = "tf-acc-1124-npm-staging"
  name      = "tf-acc-1124-npm-staging"
  format    = "npm"
  repo_type = "staging"
` + pick(`  curation_source_repository_key = artifactkeeper_repository.npm_remote.key`, ``) + `
}

resource "artifactkeeper_repository" "mcp" {
  key                          = "tf-acc-1124-mcp"
  name                         = "tf-acc-1124-mcp"
  format                       = "mcp"
  repo_type                    = "local"
  mcp_package_policy           = "` + pick("open", "own-repos") + `"
  mcp_package_repos            = ` + pick(`{ npm = artifactkeeper_repository.npm_local.key }`, `{}`) + `
  mcp_namespace_allow          = ` + pick(`["com.acme"]`, `[]`) + `
  mcp_server_deny              = ` + pick(`["com.evil/*"]`, `[]`) + `
  mcp_probe_remotes            = "` + pick("hosted_only", "off") + `"
  mcp_probe_remotes_locked     = ` + pick("true", "false") + `
  mcp_require_oci_label        = ` + pick("true", "false") + `
  mcp_require_namespace_grant  = ` + pick("true", "false") + `
  mcp_sandbox_introspection    = "` + pick("on", "off") + `"
  mcp_require_bundle_signature = ` + pick("true", "false") + `
}

resource "artifactkeeper_repository" "mcp_remote" {
  key                         = "tf-acc-1124-mcp-remote"
  name                        = "tf-acc-1124-mcp-remote"
  format                      = "mcp"
  repo_type                   = "remote"
  upstream_url                = "https://registry.modelcontextprotocol.io"
  mcp_remote_sync_paused      = true
  mcp_remote_posture          = "` + pick("allow_with_gates", "approval_required") + `"
  mcp_remote_posture_locked   = ` + pick("true", "false") + `
  mcp_auto_approve_namespaces = ` + pick(`["com.acme/*"]`, `[]`) + `
  mcp_oci_floating_tag_policy = "` + pick("hide", "pin") + `"
  mcp_remote_mode             = "` + pick("mirror", "allowlist") + `"
}

resource "artifactkeeper_repository_upstream_mode" "m" {
  repository_key = artifactkeeper_repository.npm_remote.key
  upstream_mode  = "` + pick("cache_only", "online") + `"
}

resource "artifactkeeper_repository_on_upstream_not_found" "nf" {
  repository_key        = artifactkeeper_repository.npm_remote.key
  on_upstream_not_found = "` + pick("keep", "delete") + `"
}

resource "artifactkeeper_repository_stale_if_error_grace" "g" {
  repository_key               = artifactkeeper_repository.npm_remote.key
  stale_if_error_grace_seconds = ` + pick("600", "0") + `
}

resource "artifactkeeper_repository_proxy_cache_cap" "cap" {
  repository_key = artifactkeeper_repository.npm_remote.key
  cap_bytes      = ` + pick("1073741824", "2147483648") + `
}

resource "artifactkeeper_repository_uncataloged_policy" "u" {
  repository_key     = artifactkeeper_repository.local.key
  uncataloged_policy = "` + pick("warn", "fail") + `"
}

resource "artifactkeeper_mcp_namespace_proof" "p" {
  namespace = "` + pick("com.example", "org.example") + `"
  method    = "` + pick("dns", "http") + `"
}

resource "artifactkeeper_sso_oidc" "idp" {
  name                 = "tf-acc-1124-oidc"
  issuer_url           = "https://idp.example.com"
  client_id            = "tf-acc-1124"
  client_secret        = "tf-acc-1124-client-secret"
  is_enabled           = false
  map_groups_to_groups = true
}

resource "artifactkeeper_sso_oidc_group" "grp" {
  provider_id = artifactkeeper_sso_oidc.idp.id
  name        = "` + pick("tf-acc-1124-devs", "tf-acc-1124-ops") + `"
}
`
	}

	repo := "artifactkeeper_repository."
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: config(true),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(repo+"rpm", "repodata_mode", "on_request"),
					resource.TestCheckResourceAttr(repo+"virtual", "virtual_member_fallback", "strict"),
					resource.TestCheckResourceAttr(repo+"npm_staging", "curation_source_repository_key", "tf-acc-1124-npm-remote"),
					resource.TestCheckResourceAttrPair(repo+"npm_staging", "curation_source_repo_id", repo+"npm_remote", "id"),
					resource.TestCheckResourceAttr(repo+"mcp", "mcp_package_policy", "open"),
					resource.TestCheckResourceAttr(repo+"mcp", "mcp_package_repos.npm", "tf-acc-1124-npm-local"),
					resource.TestCheckResourceAttr(repo+"mcp", "mcp_namespace_allow.0", "com.acme"),
					resource.TestCheckResourceAttr(repo+"mcp", "mcp_server_deny.0", "com.evil/*"),
					resource.TestCheckResourceAttr(repo+"mcp", "mcp_probe_remotes", "hosted_only"),
					resource.TestCheckResourceAttr(repo+"mcp", "mcp_probe_remotes_locked", "true"),
					resource.TestCheckResourceAttr(repo+"mcp", "mcp_require_oci_label", "true"),
					resource.TestCheckResourceAttr(repo+"mcp", "mcp_require_namespace_grant", "true"),
					resource.TestCheckResourceAttr(repo+"mcp", "mcp_sandbox_introspection", "on"),
					resource.TestCheckResourceAttr(repo+"mcp", "mcp_require_bundle_signature", "true"),
					resource.TestCheckNoResourceAttr(repo+"mcp", "mcp_remote_posture"),
					resource.TestCheckResourceAttr(repo+"mcp_remote", "mcp_remote_sync_paused", "true"),
					resource.TestCheckResourceAttr(repo+"mcp_remote", "mcp_remote_posture", "allow_with_gates"),
					resource.TestCheckResourceAttr(repo+"mcp_remote", "mcp_remote_posture_locked", "true"),
					resource.TestCheckResourceAttr(repo+"mcp_remote", "mcp_auto_approve_namespaces.0", "com.acme/*"),
					resource.TestCheckResourceAttr(repo+"mcp_remote", "mcp_oci_floating_tag_policy", "hide"),
					resource.TestCheckResourceAttr(repo+"mcp_remote", "mcp_remote_mode", "mirror"),
					resource.TestCheckNoResourceAttr(repo+"local", "mcp_package_policy"),
					resource.TestCheckResourceAttr("artifactkeeper_repository_upstream_mode.m", "upstream_mode", "cache_only"),
					resource.TestCheckResourceAttr("artifactkeeper_repository_on_upstream_not_found.nf", "on_upstream_not_found", "keep"),
					resource.TestCheckResourceAttr("artifactkeeper_repository_stale_if_error_grace.g", "stale_if_error_grace_seconds", "600"),
					resource.TestCheckResourceAttr("artifactkeeper_repository_proxy_cache_cap.cap", "cap_bytes", "1073741824"),
					resource.TestCheckResourceAttr("artifactkeeper_repository_uncataloged_policy.u", "uncataloged_policy", "warn"),
					resource.TestCheckResourceAttr("artifactkeeper_mcp_namespace_proof.p", "domain", "example.com"),
					resource.TestCheckResourceAttr("artifactkeeper_mcp_namespace_proof.p", "status", "pending"),
					resource.TestCheckResourceAttr("artifactkeeper_mcp_namespace_proof.p", "challenge.type", "TXT"),
					resource.TestCheckResourceAttrSet("artifactkeeper_mcp_namespace_proof.p", "challenge.value"),
					resource.TestCheckResourceAttrSet("artifactkeeper_sso_oidc_group.grp", "id"),
					resource.TestCheckResourceAttr("artifactkeeper_sso_oidc_group.grp", "external_source", "oidc"),
				),
			},
			{
				Config: config(false),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(repo+"rpm", "repodata_mode", "precomputed"),
					resource.TestCheckResourceAttr(repo+"virtual", "virtual_member_fallback", "available"),
					resource.TestCheckNoResourceAttr(repo+"npm_staging", "curation_source_repository_key"),
					resource.TestCheckNoResourceAttr(repo+"npm_staging", "curation_source_repo_id"),
					resource.TestCheckResourceAttr(repo+"mcp", "mcp_package_policy", "own-repos"),
					resource.TestCheckResourceAttr(repo+"mcp", "mcp_package_repos.%", "0"),
					resource.TestCheckResourceAttr(repo+"mcp", "mcp_namespace_allow.#", "0"),
					resource.TestCheckResourceAttr(repo+"mcp", "mcp_server_deny.#", "0"),
					resource.TestCheckResourceAttr(repo+"mcp", "mcp_probe_remotes", "off"),
					resource.TestCheckResourceAttr(repo+"mcp", "mcp_probe_remotes_locked", "false"),
					resource.TestCheckResourceAttr(repo+"mcp", "mcp_require_bundle_signature", "false"),
					resource.TestCheckResourceAttr(repo+"mcp_remote", "mcp_remote_posture", "approval_required"),
					resource.TestCheckResourceAttr(repo+"mcp_remote", "mcp_auto_approve_namespaces.#", "0"),
					resource.TestCheckResourceAttr(repo+"mcp_remote", "mcp_remote_mode", "allowlist"),
					resource.TestCheckResourceAttr("artifactkeeper_repository_upstream_mode.m", "upstream_mode", "online"),
					resource.TestCheckResourceAttr("artifactkeeper_repository_on_upstream_not_found.nf", "on_upstream_not_found", "delete"),
					resource.TestCheckResourceAttr("artifactkeeper_repository_stale_if_error_grace.g", "stale_if_error_grace_seconds", "0"),
					resource.TestCheckResourceAttr("artifactkeeper_repository_proxy_cache_cap.cap", "cap_bytes", "2147483648"),
					resource.TestCheckResourceAttr("artifactkeeper_repository_uncataloged_policy.u", "uncataloged_policy", "fail"),
					resource.TestCheckResourceAttr("artifactkeeper_mcp_namespace_proof.p", "domain", "example.org"),
					resource.TestCheckResourceAttr("artifactkeeper_mcp_namespace_proof.p", "challenge.url", "https://example.org/.well-known/ak-mcp-challenge"),
					resource.TestCheckResourceAttr("artifactkeeper_sso_oidc_group.grp", "name", "tf-acc-1124-ops"),
				),
			},
			{ResourceName: repo + "mcp", ImportState: true, ImportStateVerify: true, ImportStateVerifyIdentifierAttribute: "key", ImportStateId: "tf-acc-1124-mcp"},
			{ResourceName: repo + "mcp_remote", ImportState: true, ImportStateVerify: true, ImportStateVerifyIdentifierAttribute: "key", ImportStateId: "tf-acc-1124-mcp-remote"},
			{ResourceName: "artifactkeeper_repository_upstream_mode.m", ImportState: true, ImportStateVerify: true},
			{ResourceName: "artifactkeeper_repository_on_upstream_not_found.nf", ImportState: true, ImportStateVerify: true},
			{ResourceName: "artifactkeeper_repository_stale_if_error_grace.g", ImportState: true, ImportStateVerify: true},
			{ResourceName: "artifactkeeper_repository_proxy_cache_cap.cap", ImportState: true, ImportStateVerify: true},
			{ResourceName: "artifactkeeper_repository_uncataloged_policy.u", ImportState: true, ImportStateVerify: true},
			{ResourceName: "artifactkeeper_mcp_namespace_proof.p", ImportState: true, ImportStateVerify: true},
			{
				ResourceName:      "artifactkeeper_sso_oidc_group.grp",
				ImportState:       true,
				ImportStateVerify: true,
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					g, ok := s.RootModule().Resources["artifactkeeper_sso_oidc_group.grp"]
					if !ok {
						return "", fmt.Errorf("group not in state")
					}
					return g.Primary.Attributes["provider_id"] + "/" + g.Primary.ID, nil
				},
			},
		},
	})
}
