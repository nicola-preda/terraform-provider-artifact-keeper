package provider

import (
	"fmt"
	"os"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// TestAccWebhookSecretRotation toggles a webhook with a server-generated
// secret in place, rotates the secret in place, checks the second rotation
// inside the 24 h overlap is refused and that state keeps the prior trigger
func TestAccWebhookSecretRotation(t *testing.T) {
	if os.Getenv("TF_ACC") == "" {
		t.Skip("acceptance test; set TF_ACC to run")
	}
	testAccPreCheck(t)

	config := func(trigger string, enabled bool) string {
		return fmt.Sprintf(`
provider "artifactkeeper" {}

resource "artifactkeeper_webhook" "rot" {
  name                    = "tf-acc-webhook-rotation"
  url                     = "https://hooks.example.com/tf-acc-rotation"
  events                  = ["artifact_uploaded"]
  is_enabled              = %t
  secret_rotation_trigger = { generation = %q }
}
`, enabled, trigger)
	}

	key := "artifactkeeper_webhook.rot"
	var id, secret string
	capture := func(s *terraform.State) error {
		r := s.RootModule().Resources[key].Primary
		id, secret = r.ID, r.Attributes["secret"]
		if secret == "" {
			return fmt.Errorf("no server-generated secret in state")
		}
		return nil
	}
	same := func(attr string, want *string, equal bool) resource.TestCheckFunc {
		return resource.TestCheckResourceAttrWith(key, attr, func(v string) error {
			if (v == *want) != equal {
				return fmt.Errorf("%s = %q, previous %q, want equal=%t", attr, v, *want, equal)
			}
			return nil
		})
	}
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: config("1", true),
				Check:  resource.ComposeAggregateTestCheckFunc(capture, resource.TestCheckResourceAttr(key, "secret_rotation_active", "false")),
			},
			{
				Config: config("1", false),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(key, plancheck.ResourceActionUpdate)},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(key, "is_enabled", "false"),
					same("id", &id, true),
					same("secret", &secret, true),
				),
			},
			{
				Config: config("2", false),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(key, plancheck.ResourceActionUpdate)},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					same("id", &id, true),
					same("secret", &secret, false),
					resource.TestCheckResourceAttr(key, "secret_rotation_active", "true"),
					resource.TestCheckResourceAttr(key, "secret_rotation_trigger.generation", "2"),
					capture,
				),
			},
			{
				Config:      config("3", false),
				ExpectError: regexp.MustCompile(`one rotation per 24 hours`),
			},
			{
				Config:   config("2", false),
				PlanOnly: true,
			},
			{
				Config: config("2", false),
				Check: resource.ComposeAggregateTestCheckFunc(
					same("secret", &secret, true),
					resource.TestCheckResourceAttr(key, "secret_rotation_trigger.generation", "2"),
				),
			},
			{
				ResourceName:            key,
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"secret", "secret_rotation_trigger", "last_triggered_at"},
			},
		},
	})
}
