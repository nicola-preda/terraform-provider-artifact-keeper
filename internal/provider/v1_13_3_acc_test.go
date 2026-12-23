package provider

import (
	"fmt"
	"os"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// TestAccV1133Surface covers what Artifact Keeper 1.13.3 added: the OS release
// of a hosted Debian repository, set, changed in place and imported, and the
// repository restriction the token listings report, checked through import
func TestAccV1133Surface(t *testing.T) {
	if os.Getenv("TF_ACC") == "" {
		t.Skip("acceptance test; set TF_ACC to run")
	}
	testAccPreCheck(t)

	config := func(release string) string {
		return `
provider "artifactkeeper" {}

resource "artifactkeeper_repository" "deb" {
  key       = "tf-acc-1133-deb"
  name      = "tf-acc-1133-deb"
  format    = "debian"
  repo_type = "local"
}

resource "artifactkeeper_repository_os_release" "deb" {
  repository_key = artifactkeeper_repository.deb.key
  os_release     = "` + release + `"
}

resource "artifactkeeper_api_token" "scoped" {
  name          = "tf-acc-1133-token"
  scopes        = ["read:artifacts"]
  repo_selector = jsonencode({ match_formats = ["debian"] })
}

resource "artifactkeeper_user" "u" {
  username = "tf-acc-1133-user"
  email    = "tf-acc-1133-user@example.com"
}

resource "artifactkeeper_user_api_token" "t" {
  user_id       = artifactkeeper_user.u.id
  name          = "tf-acc-1133-user-token"
  scopes        = ["read:artifacts"]
  repo_selector = jsonencode({ match_formats = ["generic"] })
}

resource "artifactkeeper_service_account" "sa" {
  name = "tf-acc-1133-sa"
}

resource "artifactkeeper_service_account_token" "sel" {
  service_account_id = artifactkeeper_service_account.sa.id
  name               = "tf-acc-1133-sa-selector"
  scopes             = ["read:artifacts"]
  repo_selector      = jsonencode({ match_formats = ["debian"] })
}

resource "artifactkeeper_service_account_token" "ids" {
  service_account_id = artifactkeeper_service_account.sa.id
  name               = "tf-acc-1133-sa-ids"
  scopes             = ["read:artifacts"]
  repository_ids     = [artifactkeeper_repository.deb.id]
}
`
	}

	osRelease := "artifactkeeper_repository_os_release.deb"
	apiToken := "artifactkeeper_api_token.scoped"
	userToken := "artifactkeeper_user_api_token.t"
	saImportID := func(name string) resource.ImportStateIdFunc {
		return func(s *terraform.State) (string, error) {
			rs, ok := s.RootModule().Resources[name]
			if !ok {
				return "", fmt.Errorf("%s not in state", name)
			}
			return rs.Primary.Attributes["service_account_id"] + "/" + rs.Primary.ID, nil
		}
	}
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: config("debian:12"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(osRelease, "os_release", "debian:12"),
					resource.TestCheckResourceAttr(apiToken, "repository_ids.#", "0"),
					resource.TestCheckResourceAttr(userToken, "repository_ids.#", "0"),
				),
			},
			{
				Config: config("ubuntu:24.04"),
				Check:  resource.TestCheckResourceAttr(osRelease, "os_release", "ubuntu:24.04"),
			},
			{ResourceName: osRelease, ImportState: true, ImportStateVerify: true},
			{ResourceName: apiToken, ImportState: true, ImportStateVerify: true, ImportStateVerifyIgnore: []string{"token"}},
			{
				ResourceName:            userToken,
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"token"},
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					rs, ok := s.RootModule().Resources[userToken]
					if !ok {
						return "", fmt.Errorf("%s not in state", userToken)
					}
					return rs.Primary.Attributes["user_id"] + "/" + rs.Primary.ID, nil
				},
			},
			{ResourceName: "artifactkeeper_service_account_token.sel", ImportState: true, ImportStateVerify: true, ImportStateVerifyIgnore: []string{"token"}, ImportStateIdFunc: saImportID("artifactkeeper_service_account_token.sel")},
			{ResourceName: "artifactkeeper_service_account_token.ids", ImportState: true, ImportStateVerify: true, ImportStateVerifyIgnore: []string{"token"}, ImportStateIdFunc: saImportID("artifactkeeper_service_account_token.ids")},
		},
	})
}

// TestAccSystemSettingsDeprecatedUploadSize applies a configuration that still
// sets max_upload_size_bytes to a value the server would refuse, then drops it
// and reads the server's limit back, each step re-planning empty
func TestAccSystemSettingsDeprecatedUploadSize(t *testing.T) {
	if os.Getenv("TF_ACC") == "" {
		t.Skip("acceptance test; set TF_ACC to run")
	}
	testAccPreCheck(t)

	settings := "artifactkeeper_system_settings.s"
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: `
provider "artifactkeeper" {}

resource "artifactkeeper_system_settings" "s" {
  max_upload_size_bytes = 1
}
`,
				Check: resource.TestCheckResourceAttr(settings, "max_upload_size_bytes", "1"),
			},
			{
				Config: `
provider "artifactkeeper" {}

resource "artifactkeeper_system_settings" "s" {}
`,
				Check: resource.TestCheckResourceAttrWith(settings, "max_upload_size_bytes", func(v string) error {
					if v == "1" {
						return fmt.Errorf("max_upload_size_bytes still the configured 1")
					}
					return nil
				}),
			},
		},
	})
}
