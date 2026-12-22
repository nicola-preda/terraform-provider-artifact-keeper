package provider

import (
	"context"
	"os"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	acc "github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"

	"github.com/nicola-preda/terraform-provider-artifact-keeper/internal/client"
)

func TestRepositoryToModelStorageBackend(t *testing.T) {
	s3 := "s3"
	m, diags := repositoryToModel(context.Background(), &client.Repository{StorageBackend: &s3})
	if diags.HasError() {
		t.Fatal(diags)
	}
	if !m.StorageBackend.Equal(types.StringValue("s3")) {
		t.Errorf("storage_backend = %s, want \"s3\"", m.StorageBackend)
	}

	m, diags = repositoryToModel(context.Background(), &client.Repository{})
	if diags.HasError() {
		t.Fatal(diags)
	}
	if !m.StorageBackend.IsNull() {
		t.Errorf("storage_backend = %s, want null when the server omits it", m.StorageBackend)
	}
}

func TestApplyWriteOnlyRepoFieldsStorageBackend(t *testing.T) {
	cases := []struct {
		name          string
		server, prior types.String
		want          types.String
	}{
		{"server value wins", types.StringValue("filesystem"), types.StringValue("s3"), types.StringValue("filesystem")},
		{"older server keeps prior", types.StringNull(), types.StringValue("s3"), types.StringValue("s3")},
		{"older server, unset in plan", types.StringNull(), types.StringUnknown(), types.StringNull()},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dst := repositoryResourceModel{StorageBackend: tc.server}
			applyWriteOnlyRepoFields(&dst, repositoryResourceModel{StorageBackend: tc.prior})
			if !dst.StorageBackend.Equal(tc.want) {
				t.Errorf("storage_backend = %s, want %s", dst.StorageBackend, tc.want)
			}
		})
	}
}

// Runs the schema's own plan modifiers for storage_backend on an update.
func TestStorageBackendPlan(t *testing.T) {
	var sresp resource.SchemaResponse
	NewRepositoryResource().Schema(context.Background(), resource.SchemaRequest{}, &sresp)
	modifiers := sresp.Schema.Attributes["storage_backend"].(schema.StringAttribute).PlanModifiers

	existing := tftypes.NewValue(tftypes.Object{AttributeTypes: map[string]tftypes.Type{}}, map[string]tftypes.Value{})
	cases := []struct {
		name          string
		state, config types.String
		wantPlan      types.String
		wantReplace   bool
	}{
		{"imported, configured", types.StringValue("filesystem"), types.StringValue("filesystem"), types.StringValue("filesystem"), false},
		{"unset in config", types.StringValue("filesystem"), types.StringNull(), types.StringValue("filesystem"), false},
		{"configured value changed", types.StringValue("filesystem"), types.StringValue("s3"), types.StringValue("s3"), true},
		{"override removed from config", types.StringValue("s3"), types.StringNull(), types.StringValue("s3"), false},
		{"imported from an older server", types.StringNull(), types.StringValue("s3"), types.StringValue("s3"), false},
		{"older server, unset", types.StringNull(), types.StringNull(), types.StringNull(), false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			plan := tc.config
			if plan.IsNull() {
				plan = types.StringUnknown()
			}
			replace := false
			for _, m := range modifiers {
				req := planmodifier.StringRequest{
					State:       tfsdk.State{Raw: existing},
					Plan:        tfsdk.Plan{Raw: existing},
					StateValue:  tc.state,
					ConfigValue: tc.config,
					PlanValue:   plan,
				}
				resp := planmodifier.StringResponse{PlanValue: plan}
				m.PlanModifyString(context.Background(), req, &resp)
				if resp.Diagnostics.HasError() {
					t.Fatal(resp.Diagnostics)
				}
				plan = resp.PlanValue
				replace = replace || resp.RequiresReplace
			}
			if !plan.Equal(tc.wantPlan) {
				t.Errorf("plan = %s, want %s", plan, tc.wantPlan)
			}
			if replace != tc.wantReplace {
				t.Errorf("requires replace = %v, want %v", replace, tc.wantReplace)
			}
		})
	}
}

// TestAccRepositoryResource_storageBackendImport creates a repository outside
// Terraform, imports it and expects the next plan to leave it alone, with
// storage_backend set in the config and without it. Requires TF_ACC and a live
// instance.
func TestAccRepositoryResource_storageBackendImport(t *testing.T) {
	const key = "tf-acc-storage-backend"
	const addr = "artifactkeeper_repository.test"
	config := func(backend string) string {
		return `
provider "artifactkeeper" {}

resource "artifactkeeper_repository" "test" {
  key       = "tf-acc-storage-backend"
  name      = "tf-acc storage backend"
  format    = "generic"
  repo_type = "local"
` + backend + `}
`
	}
	withBackend := config("  storage_backend = \"filesystem\"\n")

	acc.Test(t, acc.TestCase{
		PreCheck: func() {
			testAccPreCheck(t)
			c := testAccClient(t)
			backend := "filesystem"
			if _, err := c.CreateRepository(context.Background(), client.CreateRepositoryRequest{
				Key: key, Name: "tf-acc storage backend", Format: "generic", RepoType: "local", StorageBackend: &backend,
			}); err != nil {
				t.Fatalf("creating repository outside Terraform: %v", err)
			}
			// Terraform destroys it once imported, this covers a failed import
			t.Cleanup(func() { _ = c.DeleteRepository(context.Background(), key) })
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []acc.TestStep{
			{
				Config:             withBackend,
				ResourceName:       addr,
				ImportState:        true,
				ImportStateId:      key,
				ImportStatePersist: true,
			},
			{
				Config: withBackend,
				ConfigPlanChecks: acc.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(addr, plancheck.ResourceActionNoop)},
				},
				Check: acc.TestCheckResourceAttr(addr, "storage_backend", "filesystem"),
			},
			{
				Config: config(""),
				ConfigPlanChecks: acc.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(addr, plancheck.ResourceActionNoop)},
				},
				Check: acc.TestCheckResourceAttr(addr, "storage_backend", "filesystem"),
			},
		},
	})
}

// testAccClient builds an API client from the acceptance-test environment.
func testAccClient(t *testing.T) *client.Client {
	t.Helper()
	c, err := client.New(client.Config{
		Endpoint: os.Getenv("ARTIFACT_KEEPER_ENDPOINT"),
		Token:    os.Getenv("ARTIFACT_KEEPER_TOKEN"),
	})
	if err != nil {
		t.Fatalf("building client: %v", err)
	}
	if os.Getenv("ARTIFACT_KEEPER_TOKEN") == "" {
		if err := c.Login(context.Background(), os.Getenv("ARTIFACT_KEEPER_USERNAME"), os.Getenv("ARTIFACT_KEEPER_PASSWORD")); err != nil {
			t.Fatalf("logging in: %v", err)
		}
	}
	return c
}
