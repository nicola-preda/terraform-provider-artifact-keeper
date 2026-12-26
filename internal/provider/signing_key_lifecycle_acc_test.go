package provider

import (
	"fmt"
	"os"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// TestAccSigningKeyLifecycle rotates a gpg key in place, checks that the
// signing config and both public key data sources follow the successor,
// revokes it, imports it and replaces it once revoked is dropped
func TestAccSigningKeyLifecycle(t *testing.T) {
	if os.Getenv("TF_ACC") == "" {
		t.Skip("acceptance test; set TF_ACC to run")
	}
	testAccPreCheck(t)

	config := func(trigger string, revoked bool) string {
		repoKey := `
data "artifactkeeper_repository_signing_public_key" "deb" {
  repository_id = artifactkeeper_repository.deb.id
  depends_on    = [artifactkeeper_repository_signing_config.deb]
}
`
		if revoked {
			repoKey = ""
		}
		return fmt.Sprintf(`
provider "artifactkeeper" {}

# The API cannot unbind a key from a signing config, so the repository, which
# takes its config with it, goes before the key
resource "artifactkeeper_repository" "deb" {
  key        = "tf-acc-signing-deb"
  name       = "tf-acc-signing-deb"
  format     = "debian"
  repo_type  = "local"
  depends_on = [artifactkeeper_signing_key.deb]
}

resource "artifactkeeper_signing_key" "deb" {
  name             = "tf-acc-signing-deb"
  key_type         = "gpg"
  uid_name         = "tf acc"
  uid_email        = "tf-acc@example.com"
  rotation_trigger = { generation = %q }
  revoked          = %t

  lifecycle {
    create_before_destroy = true
  }
}

resource "artifactkeeper_repository_signing_config" "deb" {
  repository_id  = artifactkeeper_repository.deb.id
  signing_key_id = artifactkeeper_signing_key.deb.id
  sign_metadata  = true
}

data "artifactkeeper_signing_key_public" "deb" {
  id = artifactkeeper_signing_key.deb.id
}
%s`, trigger, revoked, repoKey)
	}

	key := "artifactkeeper_signing_key.deb"
	var firstID string
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: config("1", false),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(key, "is_active", "true"),
					resource.TestCheckResourceAttr(key, "previous_key_ids.#", "0"),
					resource.TestCheckResourceAttrPair("data.artifactkeeper_signing_key_public.deb", "public_key_pem", key, "public_key_pem"),
					resource.TestCheckResourceAttrPair("data.artifactkeeper_repository_signing_public_key.deb", "public_key_pem", key, "public_key_pem"),
					func(s *terraform.State) error {
						firstID = s.RootModule().Resources[key].Primary.ID
						return nil
					},
				),
			},
			{
				Config: config("2", false),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(key, plancheck.ResourceActionUpdate)},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(key, "name", "tf-acc-signing-deb"),
					resource.TestCheckResourceAttr(key, "is_active", "true"),
					resource.TestCheckResourceAttr(key, "previous_key_ids.#", "1"),
					resource.TestCheckResourceAttrWith(key, "id", func(v string) error {
						if v == firstID {
							return fmt.Errorf("id still %s after rotation", v)
						}
						return nil
					}),
					resource.TestCheckResourceAttrWith(key, "previous_key_ids.0", func(v string) error {
						if v != firstID {
							return fmt.Errorf("previous_key_ids.0 = %s, want %s", v, firstID)
						}
						return nil
					}),
					resource.TestCheckResourceAttrPair("artifactkeeper_repository_signing_config.deb", "signing_key_id", key, "id"),
					resource.TestCheckResourceAttrPair("data.artifactkeeper_signing_key_public.deb", "public_key_pem", key, "public_key_pem"),
					resource.TestCheckResourceAttrPair("data.artifactkeeper_repository_signing_public_key.deb", "public_key_pem", key, "public_key_pem"),
				),
			},
			{
				Config: config("2", true),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(key, plancheck.ResourceActionUpdate)},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(key, "revoked", "true"),
					resource.TestCheckResourceAttr(key, "is_active", "false"),
				),
			},
			{
				ResourceName:            key,
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"name", "rotation_trigger", "previous_key_ids", "expires_at", "last_used_at"},
			},
			{
				Config: config("2", false),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(key, plancheck.ResourceActionReplace)},
				},
				Check: resource.TestCheckResourceAttr(key, "is_active", "true"),
			},
			{
				// Repository delete finishes in a background job, the key it
				// was bound to deletes only once that job is done, so the
				// repository goes a step before the key
				Config: `
provider "artifactkeeper" {}

resource "artifactkeeper_signing_key" "deb" {
  name             = "tf-acc-signing-deb"
  key_type         = "gpg"
  uid_name         = "tf acc"
  uid_email        = "tf-acc@example.com"
  rotation_trigger = { generation = "2" }

  lifecycle {
    create_before_destroy = true
  }
}
`,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(key, plancheck.ResourceActionNoop)},
				},
			},
		},
	})
}
