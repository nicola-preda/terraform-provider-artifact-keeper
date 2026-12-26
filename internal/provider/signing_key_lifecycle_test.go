package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

func TestSigningKeyName(t *testing.T) {
	prior := types.StringValue("apt key")
	cases := []struct {
		server string
		prior  types.String
		want   string
	}{
		{"apt key", prior, "apt key"},
		{"apt key (rotated)", prior, "apt key"},
		{"apt key (rotated 3)", prior, "apt key"},
		{"other (rotated)", prior, "other (rotated)"},
		{"renamed", prior, "renamed"},
		{"apt key (rotated)", types.StringNull(), "apt key (rotated)"},
	}
	for _, tc := range cases {
		if got := signingKeyName(tc.prior, tc.server); got.ValueString() != tc.want {
			t.Errorf("signingKeyName(%s, %q) = %s, want %q", tc.prior, tc.server, got, tc.want)
		}
	}
}

func TestRotationRequested(t *testing.T) {
	m := func(v string) types.Map {
		return types.MapValueMust(types.StringType, map[string]attr.Value{"v": types.StringValue(v)})
	}
	null := types.MapNull(types.StringType)
	cases := []struct {
		name         string
		prior, plan  types.Map
		wantRotation bool
	}{
		{"unchanged", m("1"), m("1"), false},
		{"changed", m("1"), m("2"), true},
		{"added", null, m("1"), true},
		{"removed", m("1"), null, false},
		{"unknown", m("1"), types.MapUnknown(types.StringType), false},
	}
	for _, tc := range cases {
		if got := rotationRequested(tc.prior, tc.plan); got != tc.wantRotation {
			t.Errorf("%s: rotationRequested = %v, want %v", tc.name, got, tc.wantRotation)
		}
	}
}

// fakeSigningKeys serves the /signing/keys routes the resource calls and
// refuses to delete a key a live successor was rotated from, as the database does
type fakeSigningKeys struct {
	mu    sync.Mutex
	keys  map[string]map[string]any
	from  map[string]string
	n     int
	calls []string
	t     *testing.T
}

func (f *fakeSigningKeys) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	p := strings.TrimPrefix(r.URL.Path, "/api/v1/signing/keys")
	f.calls = append(f.calls, r.Method+" "+p)
	w.Header().Set("Content-Type", "application/json")
	newKey := func(name string) map[string]any {
		f.n++
		id := fmt.Sprintf("k%d", f.n)
		k := map[string]any{"id": id, "name": name, "key_type": "gpg", "algorithm": "rsa4096", "public_key_pem": "PEM-" + id, "fingerprint": "FP-" + id, "is_active": true, "created_at": "2026-12-24T00:00:00Z"}
		f.keys[id] = k
		return k
	}
	id, action, _ := strings.Cut(strings.TrimPrefix(p, "/"), "/")
	switch {
	case r.Method == http.MethodPost && p == "":
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		_ = json.NewEncoder(w).Encode(newKey(body["name"].(string)))
	case f.keys[id] == nil:
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":"Signing key not found"}`))
	case r.Method == http.MethodGet && action == "":
		_ = json.NewEncoder(w).Encode(f.keys[id])
	case r.Method == http.MethodPost && action == "rotate":
		if f.keys[id]["is_active"] != true {
			w.WriteHeader(http.StatusConflict)
			return
		}
		f.keys[id]["is_active"] = false
		k := newKey(f.keys[id]["name"].(string) + " (rotated)")
		f.from[k["id"].(string)] = id
		_ = json.NewEncoder(w).Encode(k)
	case r.Method == http.MethodPost && action == "revoke":
		f.keys[id]["is_active"] = false
		_, _ = w.Write([]byte(`{"revoked":true}`))
	case r.Method == http.MethodDelete && action == "":
		for succ, pred := range f.from {
			if pred == id && f.keys[succ] != nil {
				w.WriteHeader(http.StatusInternalServerError)
				_, _ = w.Write([]byte(`{"error":"foreign key violation"}`))
				return
			}
		}
		delete(f.keys, id)
		_, _ = w.Write([]byte(`{}`))
	default:
		f.t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		w.WriteHeader(http.StatusNotFound)
	}
}

// A changed rotation_trigger rotates in place: the plan leaves id and the key
// material unknown, apply rotates, keeps the configured name and records the
// predecessor, revoked revokes the successor, destroy deletes successor first
func TestSigningKeyRotateRevokeDelete(t *testing.T) {
	fake := &fakeSigningKeys{keys: map[string]map[string]any{}, from: map[string]string{}, t: t}
	srv := httptest.NewServer(fake)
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
	const name = "artifactkeeper_signing_key"
	typ := schemas.ResourceSchemas[name].ValueType()
	provTyp := schemas.Provider.ValueType()
	if conf, err := server.ConfigureProvider(ctx, &tfprotov6.ConfigureProviderRequest{Config: dynamicValue(t, provTyp, nullObject(provTyp, nil))}); err != nil || len(protoErrors(conf.Diagnostics)) > 0 {
		t.Fatalf("ConfigureProvider: %v", err)
	}

	mapType := tftypes.Map{ElementType: tftypes.String}
	config := func(trigger string, revoked bool) tftypes.Value {
		return nullObject(typ, map[string]tftypes.Value{
			"name":             tftypes.NewValue(tftypes.String, "apt key"),
			"key_type":         tftypes.NewValue(tftypes.String, "gpg"),
			"rotation_trigger": tftypes.NewValue(mapType, map[string]tftypes.Value{"v": tftypes.NewValue(tftypes.String, trigger)}),
			"revoked":          tftypes.NewValue(tftypes.Bool, revoked),
		})
	}
	attrs := func(dv *tfprotov6.DynamicValue) map[string]tftypes.Value {
		v, err := dv.Unmarshal(typ)
		if err != nil {
			t.Fatal(err)
		}
		var out map[string]tftypes.Value
		if err := v.As(&out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	str := func(v tftypes.Value) string {
		var s string
		_ = v.As(&s)
		return s
	}
	step := func(prior *tfprotov6.DynamicValue, cfg tftypes.Value) (*tfprotov6.DynamicValue, *tfprotov6.DynamicValue) {
		t.Helper()
		cfgDV := dynamicValue(t, typ, cfg)
		// The proposed new state carries the prior computed values, as core sends it
		proposed := cfgDV
		if prior != nil {
			p := attrs(prior)
			for k, v := range attrs(cfgDV) {
				if !v.IsNull() {
					p[k] = v
				}
			}
			proposed = dynamicValue(t, typ, tftypes.NewValue(typ, p))
		} else {
			prior = dynamicValue(t, typ, tftypes.NewValue(typ, nil))
		}
		plan, err := server.PlanResourceChange(ctx, &tfprotov6.PlanResourceChangeRequest{TypeName: name, PriorState: prior, ProposedNewState: proposed, Config: cfgDV})
		if err != nil || len(protoErrors(plan.Diagnostics)) > 0 {
			t.Fatalf("plan: %v %v", err, protoErrors(plan.Diagnostics))
		}
		if len(plan.RequiresReplace) > 0 {
			t.Fatalf("plan replaces: %v", plan.RequiresReplace)
		}
		apply, err := server.ApplyResourceChange(ctx, &tfprotov6.ApplyResourceChangeRequest{TypeName: name, PriorState: prior, PlannedState: plan.PlannedState, Config: cfgDV})
		if err != nil || len(protoErrors(apply.Diagnostics)) > 0 {
			t.Fatalf("apply: %v %v", err, protoErrors(apply.Diagnostics))
		}
		return plan.PlannedState, apply.NewState
	}

	_, created := step(nil, config("1", false))
	if got := str(attrs(created)["id"]); got != "k1" {
		t.Fatalf("created id = %s", got)
	}

	planned, rotated := step(created, config("2", false))
	if attrs(planned)["id"].IsKnown() || attrs(planned)["public_key_pem"].IsKnown() {
		t.Errorf("rotation plan keeps id or public_key_pem known")
	}
	a := attrs(rotated)
	if str(a["id"]) != "k2" || str(a["public_key_pem"]) != "PEM-k2" || str(a["name"]) != "apt key" {
		t.Errorf("after rotation id=%s pem=%s name=%s", str(a["id"]), str(a["public_key_pem"]), str(a["name"]))
	}
	var prev []tftypes.Value
	_ = a["previous_key_ids"].As(&prev)
	if len(prev) != 1 || str(prev[0]) != "k1" {
		t.Errorf("previous_key_ids = %v, want [k1]", prev)
	}

	_, revoked := step(rotated, config("2", true))
	var active bool
	_ = attrs(revoked)["is_active"].As(&active)
	if active || str(attrs(revoked)["id"]) != "k2" {
		t.Errorf("after revoke id=%s is_active=%v", str(attrs(revoked)["id"]), active)
	}

	null := dynamicValue(t, typ, tftypes.NewValue(typ, nil))
	del, err := server.ApplyResourceChange(ctx, &tfprotov6.ApplyResourceChangeRequest{TypeName: name, PriorState: revoked, PlannedState: null, Config: null})
	if err != nil || len(protoErrors(del.Diagnostics)) > 0 {
		t.Fatalf("destroy: %v %v", err, protoErrors(del.Diagnostics))
	}
	if len(fake.keys) != 0 {
		t.Errorf("keys left after destroy: %v", fake.keys)
	}
	var deletes []string
	for _, c := range fake.calls {
		if strings.HasPrefix(c, "DELETE") {
			deletes = append(deletes, c)
		}
	}
	if strings.Join(deletes, ",") != "DELETE /k2,DELETE /k1" {
		t.Errorf("deletes = %v, want successor first", deletes)
	}
}
