package client

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

// An env-bootstrapped OIDC provider returns an env_owned_keys array inside
// attribute_mapping (artifact-keeper#7506), which must not fail the decode
func TestGetOidcConfigDropsNonStringMappingValues(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"id":"p1","name":"env","attribute_mapping":{
			"groups_claim":"groups",
			"admin_group":"Admins",
			"env_owned_keys":["groups_claim","admin_group"],
			"odd":{"nested":true},
			"gone":null,
			"n":1
		}}`))
	}))
	defer srv.Close()

	c, err := New(Config{Endpoint: srv.URL, Token: "x"})
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := c.GetOidcConfig(context.Background(), "p1")
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"groups_claim": "groups", "admin_group": "Admins"}
	if !reflect.DeepEqual(map[string]string(cfg.AttributeMapping), want) {
		t.Fatalf("attribute_mapping = %v, want %v", cfg.AttributeMapping, want)
	}
}

func TestClaimMapNullAndEmpty(t *testing.T) {
	for in, wantNil := range map[string]bool{`{"attribute_mapping":null}`: true, `{}`: true, `{"attribute_mapping":{}}`: false} {
		var cfg OidcConfig
		if err := json.Unmarshal([]byte(in), &cfg); err != nil {
			t.Fatalf("%s: %v", in, err)
		}
		if (cfg.AttributeMapping == nil) != wantNil {
			t.Fatalf("%s: nil = %v, want %v", in, cfg.AttributeMapping == nil, wantNil)
		}
	}
}

// A replacing update keeps the boolean settings an admin set in the UI
func TestUpdateOidcConfigKeepsNonStringMappingValues(t *testing.T) {
	var sent map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPut {
			if err := json.NewDecoder(r.Body).Decode(&sent); err != nil {
				t.Error(err)
			}
		}
		_, _ = w.Write([]byte(`{"id":"p1","attribute_mapping":{
			"groups_claim":"old",
			"username_claim":"gone",
			"rp_initiated_logout":true,
			"fetch_userinfo_groups":false,
			"env_owned_keys":["groups_claim"],
			"post_logout_redirect_uri":null
		}}`))
	}))
	defer srv.Close()

	c, err := New(Config{Endpoint: srv.URL, Token: "x"})
	if err != nil {
		t.Fatal(err)
	}
	replace := true
	if _, err := c.UpdateOidcConfig(context.Background(), "p1", OidcConfigRequest{
		AttributeMapping:        map[string]string{"groups_claim": "groups"},
		AttributeMappingReplace: &replace,
	}); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"groups_claim":          "groups",
		"rp_initiated_logout":   true,
		"fetch_userinfo_groups": false,
		"env_owned_keys":        []any{"groups_claim"},
	}
	if !reflect.DeepEqual(sent["attribute_mapping"], want) || sent["attribute_mapping_replace"] != true {
		t.Fatalf("sent %v, want attribute_mapping %v with replace", sent, want)
	}

	// no mapping in the request: no extra GET, nothing added
	sent = nil
	name := "n"
	if _, err := c.UpdateOidcConfig(context.Background(), "p1", OidcConfigRequest{Name: &name}); err != nil {
		t.Fatal(err)
	}
	if _, ok := sent["attribute_mapping"]; ok {
		t.Fatalf("sent attribute_mapping without one in the request: %v", sent)
	}
}

// The list behind data.artifactkeeper_sso_oidc decodes through the same type
func TestListOidcConfigsDropsNonStringMappingValues(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`[
			{"id":"p1","name":"env","attribute_mapping":{"groups_claim":"groups","env_owned_keys":["groups_claim"],"rp_initiated_logout":true}},
			{"id":"p2","name":"plain","attribute_mapping":{"email_claim":"mail"}}
		]`))
	}))
	defer srv.Close()

	c, err := New(Config{Endpoint: srv.URL, Token: "x"})
	if err != nil {
		t.Fatal(err)
	}
	list, err := c.ListOidcConfigs(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 {
		t.Fatalf("got %d providers", len(list))
	}
	if want := map[string]string{"groups_claim": "groups"}; !reflect.DeepEqual(map[string]string(list[0].AttributeMapping), want) {
		t.Errorf("env provider mapping = %v, want %v", list[0].AttributeMapping, want)
	}
	if want := map[string]string{"email_claim": "mail"}; !reflect.DeepEqual(map[string]string(list[1].AttributeMapping), want) {
		t.Errorf("plain provider mapping = %v, want %v", list[1].AttributeMapping, want)
	}
}
