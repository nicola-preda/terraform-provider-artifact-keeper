package provider

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

const (
	accMcpRemote  = "tf-acc-mcp-pin"
	accMcpServer  = "io.github.modelcontextprotocol/server-everything"
	accMcpSeeded  = "2.4.0"
	accMcpPinned  = "2.5.0"
	accMcpUpdated = "tf-acc pin, reviewed"
)

// accAPI calls the API under test with the acceptance token
func accAPI(t *testing.T, method, path string, body any, out any) int {
	t.Helper()
	var rd *bytes.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	} else {
		rd = bytes.NewReader(nil)
	}
	req, err := http.NewRequest(method, strings.TrimRight(os.Getenv("ARTIFACT_KEEPER_ENDPOINT"), "/")+"/api/v1"+path, rd)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+os.Getenv("ARTIFACT_KEEPER_TOKEN"))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if out != nil {
		_ = json.NewDecoder(resp.Body).Decode(out)
	}
	return resp.StatusCode
}

// seedMcpCatalog puts the server name in the Remote's catalog through a seed
// job, a pin never adds a name
func seedMcpCatalog(t *testing.T) {
	var job struct {
		JobID  string `json:"jobId"`
		Status string `json:"status"`
		Items  []struct {
			State  string  `json:"state"`
			Reason *string `json:"reason"`
		} `json:"items"`
	}
	if code := accAPI(t, http.MethodPost, "/repositories/"+accMcpRemote+"/mcp/seed", map[string]any{"servers": []map[string]string{{"name": accMcpServer, "version": accMcpSeeded}}}, &job); code != http.StatusAccepted {
		t.Fatalf("seed: HTTP %d", code)
	}
	id := job.JobID
	for i := 0; i < 120; i++ {
		accAPI(t, http.MethodGet, "/repositories/"+accMcpRemote+"/mcp/seed/"+id, nil, &job)
		if len(job.Items) == 1 && job.Items[0].State != "pending" {
			if s := job.Items[0].State; s != "pinned" && s != "already_pinned" && s != "failed" {
				t.Fatalf("seed item %s: %v", s, job.Items[0].Reason)
			}
			return
		}
		time.Sleep(time.Second)
	}
	t.Fatalf("seed job %s still %s", id, job.Status)
}

// TestAccRepositoryMcpPin pins a version of a server the catalog holds,
// changes the reason in place, imports it, and checks destroy reopens it
func TestAccRepositoryMcpPin(t *testing.T) {
	if os.Getenv("TF_ACC") == "" {
		t.Skip("acceptance test; set TF_ACC to run")
	}
	testAccPreCheck(t)
	if os.Getenv("ARTIFACT_KEEPER_TOKEN") == "" {
		t.Skip("seeding the catalog needs ARTIFACT_KEEPER_TOKEN")
	}

	repo := fmt.Sprintf(`
provider "artifactkeeper" {}

resource "artifactkeeper_repository" "mcp" {
  key                    = %q
  name                   = %q
  format                 = "mcp"
  repo_type              = "remote"
  upstream_url           = "https://registry.modelcontextprotocol.io"
  mcp_remote_sync_paused = true
}
`, accMcpRemote, accMcpRemote)
	pin := func(reason string) string {
		return repo + fmt.Sprintf(`
resource "artifactkeeper_repository_mcp_pin" "p" {
  repository_key = artifactkeeper_repository.mcp.key
  name           = %q
  version        = %q
  reason         = %q
}
`, accMcpServer, accMcpPinned, reason)
	}
	pinStatus := func(want string) resource.TestCheckFunc {
		return func(*terraform.State) error {
			var item struct {
				Pins []struct {
					Version string `json:"version"`
					Status  string `json:"status"`
				} `json:"pins"`
			}
			accAPI(t, http.MethodGet, "/repositories/"+accMcpRemote+"/mcp/catalog/servers/"+accMcpServer, nil, &item)
			for _, p := range item.Pins {
				if p.Version == accMcpPinned {
					if p.Status != want {
						return fmt.Errorf("pin %s is %s, want %s", accMcpPinned, p.Status, want)
					}
					return nil
				}
			}
			return fmt.Errorf("no pin of %s in %+v", accMcpPinned, item)
		}
	}
	key := "artifactkeeper_repository_mcp_pin.p"
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{Config: repo},
			{
				PreConfig: func() { seedMcpCatalog(t) },
				Config:    pin("tf-acc pin"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(key, "status", "approved"),
					resource.TestCheckResourceAttrSet(key, "id"),
					resource.TestCheckResourceAttrSet(key, "catalog_id"),
					pinStatus("approved"),
				),
			},
			{
				Config: pin(accMcpUpdated),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(key, plancheck.ResourceActionUpdate)},
				},
				Check: resource.TestCheckResourceAttr(key, "reason", accMcpUpdated),
			},
			{
				ResourceName:      key,
				ImportState:       true,
				ImportStateId:     accMcpRemote + "/" + accMcpServer + "@" + accMcpPinned,
				ImportStateVerify: true,
				// The import id is not the pin's row id
				ImportStateVerifyIdentifierAttribute: "version",
			},
			{
				Config: repo,
				Check:  pinStatus("review"),
			},
			{
				Config: pin("tf-acc pin again"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(key, "status", "approved"),
					pinStatus("approved"),
				),
			},
		},
	})
}

// TestAccMcpNamespaceProofVerification checks a proof whose challenge is not
// published fails the apply with Artifact Keeper's reason, a published one
// needs a real domain
func TestAccMcpNamespaceProofVerification(t *testing.T) {
	if os.Getenv("TF_ACC") == "" {
		t.Skip("acceptance test; set TF_ACC to run")
	}
	testAccPreCheck(t)

	proof := `
provider "artifactkeeper" {}

resource "artifactkeeper_mcp_namespace_proof" "p" {
  namespace = "com.example.tf-acc-verify"
  method    = "http"
}
`
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: proof + `
resource "artifactkeeper_mcp_namespace_proof_verification" "v" {
  proof_id      = artifactkeeper_mcp_namespace_proof.p.id
  retry_timeout = "0s"
}
`,
				ExpectError: regexp.MustCompile(`MCP namespace proof did not verify`),
			},
			{
				Config: proof,
				Check:  resource.TestCheckResourceAttr("artifactkeeper_mcp_namespace_proof.p", "status", "failed"),
			},
		},
	})
}
