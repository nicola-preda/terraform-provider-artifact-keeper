package provider

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/nicola-preda/terraform-provider-artifact-keeper/internal/client"
)

func TestFindOne(t *testing.T) {
	items := []client.Peer{{ID: "1", Name: "a"}, {ID: "2", Name: "b"}, {ID: "3", Name: "b"}}
	name := func(p client.Peer) string { return p.Name }
	if p, err := findOne(items, "peer", "a", name); err != nil || p.ID != "1" {
		t.Errorf("a: %v %v", p, err)
	}
	if _, err := findOne(items, "peer", "c", name); err == nil || err.Error() != `no peer named "c"` {
		t.Errorf("missing: %v", err)
	}
	if _, err := findOne(items, "peer", "b", name); err == nil || err.Error() != `2 peers are named "b"` {
		t.Errorf("ambiguous: %v", err)
	}
}

func TestServiceAccountUsername(t *testing.T) {
	for in, want := range map[string]string{"deploy": "svc-deploy", "CI-Runner": "svc-ci-runner", "my build agent": "svc-my-build-agent", "svc-deploy": "svc-deploy"} {
		if got := serviceAccountUsername(in); got != want {
			t.Errorf("serviceAccountUsername(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDecodeJWKS(t *testing.T) {
	doc, kids, err := decodeJWKS(json.RawMessage(`{ "keys": [ {"kty":"OKP","kid":"k1","crv":"Ed25519","x":"AA","alg":"EdDSA","use":"sig"} ] }`))
	if err != nil {
		t.Fatal(err)
	}
	if doc != `{"keys":[{"alg":"EdDSA","crv":"Ed25519","kid":"k1","kty":"OKP","use":"sig","x":"AA"}]}` {
		t.Errorf("doc = %s", doc)
	}
	if len(kids) != 1 || kids[0] != "k1" {
		t.Errorf("kids = %v", kids)
	}
	if _, kids, err := decodeJWKS(json.RawMessage(`{"keys":[]}`)); err != nil || kids == nil || len(kids) != 0 {
		t.Errorf("empty set: kids = %v, err = %v", kids, err)
	}
}

func TestSystemConfigToModel(t *testing.T) {
	raw := `{"max_upload_size_bytes":10,"demo_mode":false,"guest_access_enabled":true,"auth":{"oidc_enabled":true,"ldap_enabled":false,"sso_enabled":true,"local_login_enabled":true},"ui":{"hidden_nav_items":[]},"storage_backend":"filesystem","new_field":1}`
	var sc client.SystemConfig
	if err := json.Unmarshal([]byte(raw), &sc); err != nil {
		t.Fatal(err)
	}
	sc.Raw = json.RawMessage(raw)
	m, diags := systemConfigToModel(context.Background(), &sc)
	if diags.HasError() {
		t.Fatal(diags)
	}
	if m.MaxUploadSizeBytes.ValueInt64() != 10 || !m.OidcEnabled.ValueBool() || m.StorageBackend.ValueString() != "filesystem" || !m.SearchEngine.IsNull() {
		t.Errorf("model = %+v", m)
	}
	if !m.TrivyEnabled.IsNull() {
		t.Errorf("trivy_enabled = %s, want null without scanners", m.TrivyEnabled)
	}
	if m.HiddenNavItems.IsNull() || len(m.HiddenNavItems.Elements()) != 0 {
		t.Errorf("hidden_nav_items = %s, want empty", m.HiddenNavItems)
	}
	var back map[string]any
	if err := json.Unmarshal([]byte(m.JSON.ValueString()), &back); err != nil || back["new_field"] != float64(1) {
		t.Errorf("json = %s", m.JSON)
	}
}
