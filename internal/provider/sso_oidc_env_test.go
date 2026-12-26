package provider

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

const envOidcProvider = `{"id":"p1","name":"env-oidc","issuer_url":"https://idp.example.com","client_id":"ak","has_secret":true,"scopes":["openid"],"is_enabled":true,
"attribute_mapping":{"groups_claim":"groups","admin_group":"Admins","env_owned_keys":["groups_claim","admin_group"],"rp_initiated_logout":true},
"created_at":"2026-12-26T00:00:00Z","updated_at":"2026-12-26T00:00:00Z"}`

// An OIDC provider bootstrapped from OIDC_* env vars (issue #29) reads through
// the resource and through the data source, which goes through the list
func TestSsoOidcEnvBootstrappedReads(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/admin/sso/oidc":
			_, _ = w.Write([]byte("[" + envOidcProvider + "]"))
		case "/api/v1/admin/sso/oidc/p1":
			_, _ = w.Write([]byte(envOidcProvider))
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	t.Setenv("ARTIFACT_KEEPER_ENDPOINT", srv.URL)
	t.Setenv("ARTIFACT_KEEPER_TOKEN", "test-token")

	ctx := context.Background()
	server, err := providerserver.NewProtocol6WithError(New("test")())()
	if err != nil {
		t.Fatal(err)
	}
	schemas, err := server.GetProviderSchema(ctx, &tfprotov6.GetProviderSchemaRequest{})
	if err != nil {
		t.Fatal(err)
	}
	provTyp := schemas.Provider.ValueType()
	if conf, err := server.ConfigureProvider(ctx, &tfprotov6.ConfigureProviderRequest{Config: dynamicValue(t, provTyp, nullObject(provTyp, nil))}); err != nil || len(protoErrors(conf.Diagnostics)) > 0 {
		t.Fatalf("ConfigureProvider: %v", err)
	}

	mapping := func(typ tftypes.Type, dv *tfprotov6.DynamicValue) map[string]tftypes.Value {
		t.Helper()
		v, err := dv.Unmarshal(typ)
		if err != nil {
			t.Fatal(err)
		}
		var attrs map[string]tftypes.Value
		if err := v.As(&attrs); err != nil {
			t.Fatal(err)
		}
		return attrs
	}

	rTyp := schemas.ResourceSchemas["artifactkeeper_sso_oidc"].ValueType()
	imp, err := server.ImportResourceState(ctx, &tfprotov6.ImportResourceStateRequest{TypeName: "artifactkeeper_sso_oidc", ID: "p1"})
	if err != nil || len(protoErrors(imp.Diagnostics)) > 0 || len(imp.ImportedResources) != 1 {
		t.Fatalf("import: %v %v", err, protoErrors(imp.Diagnostics))
	}
	read, err := server.ReadResource(ctx, &tfprotov6.ReadResourceRequest{TypeName: "artifactkeeper_sso_oidc", CurrentState: imp.ImportedResources[0].State})
	if err != nil || len(protoErrors(read.Diagnostics)) > 0 {
		t.Fatalf("resource read: %v %v", err, protoErrors(read.Diagnostics))
	}
	var am map[string]tftypes.Value
	if err := mapping(rTyp, read.NewState)["attribute_mapping"].As(&am); err != nil {
		t.Fatal(err)
	}
	if len(am) != 2 || am["groups_claim"].String() != `tftypes.String<"groups">` {
		t.Errorf("resource attribute_mapping = %v, want groups_claim and admin_group only", am)
	}

	dTyp := schemas.DataSourceSchemas["artifactkeeper_sso_oidc"].ValueType()
	cfg := dynamicValue(t, dTyp, nullObject(dTyp, map[string]tftypes.Value{"name": tftypes.NewValue(tftypes.String, "env-oidc")}))
	ds, err := server.ReadDataSource(ctx, &tfprotov6.ReadDataSourceRequest{TypeName: "artifactkeeper_sso_oidc", Config: cfg})
	if err != nil || len(protoErrors(ds.Diagnostics)) > 0 {
		t.Fatalf("data source read: %v %v", err, protoErrors(ds.Diagnostics))
	}
	var id string
	if err := mapping(dTyp, ds.State)["id"].As(&id); err != nil || id != "p1" {
		t.Errorf("data source id = %q, %v", id, err)
	}
}
