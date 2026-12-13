package provider

import (
	"os"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// TestAccV1130Surface covers what Artifact Keeper 1.13.0 added: the Composer
// and Generic Remote fields on the repository, the upstream limits of a
// Remote and the build retention system settings. Each value is created,
// changed in place, then imported
func TestAccV1130Surface(t *testing.T) {
	if os.Getenv("TF_ACC") == "" {
		t.Skip("acceptance test; set TF_ACC to run")
	}
	testAccPreCheck(t)
	testAccSkipIfEndpointMissing(t, "GET", "/admin/security/vuln-db")

	config := func(first bool) string {
		pick := func(a, b string) string {
			if first {
				return a
			}
			return b
		}
		return `
provider "artifactkeeper" {}

resource "artifactkeeper_repository" "composer" {
  key                      = "tf-acc-1130-composer"
  name                     = "tf-acc-1130-composer"
  format                   = "composer"
  repo_type                = "remote"
  upstream_url             = "https://repo.packagist.org"
  composer_upstream_search = ` + pick("true", "false") + `
}

resource "artifactkeeper_repository" "generic" {
  key                            = "tf-acc-1130-generic"
  name                           = "tf-acc-1130-generic"
  format                         = "generic"
  repo_type                      = "remote"
  upstream_url                   = "https://go.dev/dl/"
  generic_forwarded_query_params = ` + pick(`["mode", "include"]`, `[]`) + `
}

resource "artifactkeeper_repository_upstream_limits" "l" {
  repository_key   = artifactkeeper_repository.generic.key
  max_object_bytes = ` + pick("1073741824", "2147483648") + `
` + pick(`  bytes_per_day    = 10737418240`, ``) + `
}

resource "artifactkeeper_system_settings" "s" {
  build_retention_days      = ` + pick("90", "0") + `
  build_retention_keep_last = ` + pick("25", "0") + `
}
`
	}

	repo := "artifactkeeper_repository."
	limits := "artifactkeeper_repository_upstream_limits.l"
	settings := "artifactkeeper_system_settings.s"
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: config(true),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(repo+"composer", "composer_upstream_search", "true"),
					resource.TestCheckNoResourceAttr(repo+"composer", "generic_forwarded_query_params.#"),
					resource.TestCheckResourceAttr(repo+"generic", "generic_forwarded_query_params.#", "2"),
					resource.TestCheckTypeSetElemAttr(repo+"generic", "generic_forwarded_query_params.*", "mode"),
					resource.TestCheckNoResourceAttr(repo+"generic", "composer_upstream_search"),
					resource.TestCheckResourceAttr(limits, "max_object_bytes", "1073741824"),
					resource.TestCheckResourceAttr(limits, "bytes_per_day", "10737418240"),
					resource.TestCheckResourceAttr(settings, "build_retention_days", "90"),
					resource.TestCheckResourceAttr(settings, "build_retention_keep_last", "25"),
				),
			},
			{
				Config: config(false),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(repo+"composer", "composer_upstream_search", "false"),
					resource.TestCheckResourceAttr(repo+"generic", "generic_forwarded_query_params.#", "0"),
					resource.TestCheckResourceAttr(limits, "max_object_bytes", "2147483648"),
					resource.TestCheckNoResourceAttr(limits, "bytes_per_day"),
					resource.TestCheckResourceAttr(settings, "build_retention_days", "0"),
					resource.TestCheckResourceAttr(settings, "build_retention_keep_last", "0"),
				),
			},
			{ResourceName: repo + "composer", ImportState: true, ImportStateVerify: true, ImportStateVerifyIdentifierAttribute: "key", ImportStateId: "tf-acc-1130-composer"},
			{ResourceName: repo + "generic", ImportState: true, ImportStateVerify: true, ImportStateVerifyIdentifierAttribute: "key", ImportStateId: "tf-acc-1130-generic"},
			{ResourceName: limits, ImportState: true, ImportStateVerify: true},
		},
	})
}
