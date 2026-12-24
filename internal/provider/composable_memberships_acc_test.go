package provider

import (
	"fmt"
	"os"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// TestAccComposableMemberships builds a virtual repository's members and a
// lifecycle policy's assignments from single resources, re-plans empty
// (neither parent drifts), imports them and detaches one assignment
func TestAccComposableMemberships(t *testing.T) {
	if os.Getenv("TF_ACC") == "" {
		t.Skip("acceptance test; set TF_ACC to run")
	}
	testAccPreCheck(t)

	config := func(withSecond bool) string {
		second, description := "", "two assignments"
		if !withSecond {
			description = "one assignment"
		}
		if withSecond {
			second = `
resource "artifactkeeper_lifecycle_policy_assignment" "b" {
  policy_id     = artifactkeeper_lifecycle_policy.p.id
  repository_id = artifactkeeper_repository.b.id
}
`
		}
		return `
provider "artifactkeeper" {}

resource "artifactkeeper_repository" "a" {
  key       = "tf-acc-compose-a"
  name      = "tf-acc-compose-a"
  format    = "generic"
  repo_type = "local"
}

resource "artifactkeeper_repository" "b" {
  key       = "tf-acc-compose-b"
  name      = "tf-acc-compose-b"
  format    = "generic"
  repo_type = "local"
}

resource "artifactkeeper_repository" "v" {
  key       = "tf-acc-compose-v"
  name      = "tf-acc-compose-v"
  format    = "generic"
  repo_type = "virtual"
}

resource "artifactkeeper_repository_virtual_member" "a" {
  repository_key = artifactkeeper_repository.v.key
  member_key     = artifactkeeper_repository.a.key
  priority       = 5
}

resource "artifactkeeper_repository_virtual_member" "b" {
  repository_key = artifactkeeper_repository.v.key
  member_key     = artifactkeeper_repository.b.key
  depends_on     = [artifactkeeper_repository_virtual_member.a]
}

resource "artifactkeeper_lifecycle_policy" "p" {
  name        = "tf-acc-compose-policy"
  description = "` + description + `"
  policy_type = "max_versions"
  config      = jsonencode({ max_versions = 5 })
}

resource "artifactkeeper_lifecycle_policy_assignment" "a" {
  policy_id     = artifactkeeper_lifecycle_policy.p.id
  repository_id = artifactkeeper_repository.a.id
}
` + second
	}

	attrsID := func(name string, a, b string) resource.ImportStateIdFunc {
		return func(s *terraform.State) (string, error) {
			rs, ok := s.RootModule().Resources[name]
			if !ok {
				return "", fmt.Errorf("%s not in state", name)
			}
			return rs.Primary.Attributes[a] + "/" + rs.Primary.Attributes[b], nil
		}
	}
	policy := "artifactkeeper_lifecycle_policy.p"
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: config(true),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("artifactkeeper_repository_virtual_member.a", "priority", "5"),
					resource.TestCheckResourceAttr("artifactkeeper_repository_virtual_member.b", "priority", "6"),
					resource.TestCheckResourceAttrPair("artifactkeeper_repository_virtual_member.a", "member_repo_id", "artifactkeeper_repository.a", "id"),
				),
			},
			{
				// Refresh reports both assignments on the policy, still no diff
				Config: config(true),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.TestCheckResourceAttr(policy, "repository_ids.#", "2"),
			},
			{ResourceName: "artifactkeeper_repository_virtual_member.a", ImportState: true, ImportStateVerify: true, ImportStateIdFunc: attrsID("artifactkeeper_repository_virtual_member.a", "repository_key", "member_key")},
			{ResourceName: "artifactkeeper_repository_virtual_member.b", ImportState: true, ImportStateVerify: true, ImportStateIdFunc: attrsID("artifactkeeper_repository_virtual_member.b", "repository_key", "member_key")},
			{ResourceName: "artifactkeeper_lifecycle_policy_assignment.b", ImportState: true, ImportStateVerify: true, ImportStateIdFunc: attrsID("artifactkeeper_lifecycle_policy_assignment.b", "policy_id", "repository_id")},
			{
				// Detaching b while the policy itself is updated must not attach it again
				Config: config(false),
			},
			{
				Config: config(false),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(policy, "repository_ids.#", "1"),
					resource.TestCheckResourceAttrPair(policy, "repository_ids.0", "artifactkeeper_repository.a", "id"),
				),
			},
		},
	})
}
