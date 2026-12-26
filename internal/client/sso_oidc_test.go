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
