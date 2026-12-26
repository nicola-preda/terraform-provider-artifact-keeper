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

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// fakeWebhooks serves the /webhooks routes, generates a secret when the create
// carries none and refuses a second rotation inside the overlap window
type fakeWebhooks struct {
	mu       sync.Mutex
	hooks    map[string]map[string]any
	n        int
	rotating map[string]bool
	calls    []string
	t        *testing.T
}

func (f *fakeWebhooks) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	p := strings.TrimPrefix(r.URL.Path, "/api/v1/webhooks")
	f.calls = append(f.calls, r.Method+" "+p)
	w.Header().Set("Content-Type", "application/json")
	id, action, _ := strings.Cut(strings.TrimPrefix(p, "/"), "/")
	switch {
	case r.Method == http.MethodPost && p == "":
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		f.n++
		id := fmt.Sprintf("w%d", f.n)
		secret, _ := body["secret"].(string)
		if secret == "" {
			secret = fmt.Sprintf("gen-%d", f.n)
		}
		h := map[string]any{"id": id, "name": body["name"], "url": body["url"], "events": body["events"], "is_enabled": true, "payload_template": "generic", "event_schema_version": "2026-04-01", "signing_mode": "hmac", "secret_digest": "whsec_..." + secret, "secret_rotation_active": false, "created_at": "2026-12-26T00:00:00Z"}
		f.hooks[id] = h
		out := map[string]any{"secret": secret}
		for k, v := range h {
			out[k] = v
		}
		_ = json.NewEncoder(w).Encode(out)
	case f.hooks[id] == nil:
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":"Webhook not found"}`))
	case r.Method == http.MethodGet && action == "":
		_ = json.NewEncoder(w).Encode(f.hooks[id])
	case r.Method == http.MethodPost && (action == "enable" || action == "disable"):
		f.hooks[id]["is_enabled"] = action == "enable"
		_, _ = w.Write([]byte(`{}`))
	case r.Method == http.MethodPost && action == "rotate-secret":
		if f.rotating[id] {
			w.WriteHeader(http.StatusConflict)
			_, _ = w.Write([]byte(`{"error":"rotation_already_in_progress","expires_at":"2026-12-27T00:00:00Z"}`))
			return
		}
		f.rotating[id] = true
		f.n++
		secret := fmt.Sprintf("rot-%d", f.n)
		f.hooks[id]["secret_digest"] = "whsec_..." + secret
		f.hooks[id]["secret_rotation_active"] = true
		_ = json.NewEncoder(w).Encode(map[string]any{"id": id, "secret": secret, "secret_digest": "whsec_..." + secret, "previous_secret_expires_at": "2026-12-27T00:00:00Z"})
	case r.Method == http.MethodDelete && action == "":
		delete(f.hooks, id)
		_, _ = w.Write([]byte(`{}`))
	default:
		f.t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		w.WriteHeader(http.StatusNotFound)
	}
}

// A changed secret_rotation_trigger rotates in place and stores the returned
// secret, an is_enabled toggle keeps the secret, a second rotation inside the
// overlap window fails the apply and keeps the old trigger in state
func TestWebhookSecretRotation(t *testing.T) {
	fake := &fakeWebhooks{hooks: map[string]map[string]any{}, rotating: map[string]bool{}, t: t}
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
	const name = "artifactkeeper_webhook"
	typ := schemas.ResourceSchemas[name].ValueType()
	provTyp := schemas.Provider.ValueType()
	if conf, err := server.ConfigureProvider(ctx, &tfprotov6.ConfigureProviderRequest{Config: dynamicValue(t, provTyp, nullObject(provTyp, nil))}); err != nil || len(protoErrors(conf.Diagnostics)) > 0 {
		t.Fatalf("ConfigureProvider: %v", err)
	}

	mapType := tftypes.Map{ElementType: tftypes.String}
	config := func(secret, trigger string, enabled bool) tftypes.Value {
		set := map[string]tftypes.Value{
			"name":       tftypes.NewValue(tftypes.String, "hook"),
			"url":        tftypes.NewValue(tftypes.String, "https://hooks.example.com/ak"),
			"events":     tftypes.NewValue(tftypes.List{ElementType: tftypes.String}, []tftypes.Value{tftypes.NewValue(tftypes.String, "artifact_uploaded")}),
			"is_enabled": tftypes.NewValue(tftypes.Bool, enabled),
		}
		if secret != "" {
			set["secret"] = tftypes.NewValue(tftypes.String, secret)
		}
		if trigger != "" {
			set["secret_rotation_trigger"] = tftypes.NewValue(mapType, map[string]tftypes.Value{"v": tftypes.NewValue(tftypes.String, trigger)})
		}
		return nullObject(typ, set)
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
	plan := func(prior *tfprotov6.DynamicValue, cfg tftypes.Value) (*tfprotov6.PlanResourceChangeResponse, *tfprotov6.DynamicValue, *tfprotov6.DynamicValue) {
		t.Helper()
		cfgDV := dynamicValue(t, typ, cfg)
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
		pl, err := server.PlanResourceChange(ctx, &tfprotov6.PlanResourceChangeRequest{TypeName: name, PriorState: prior, ProposedNewState: proposed, Config: cfgDV})
		if err != nil || len(protoErrors(pl.Diagnostics)) > 0 {
			t.Fatalf("plan: %v %v", err, protoErrors(pl.Diagnostics))
		}
		return pl, prior, cfgDV
	}
	apply := func(prior *tfprotov6.DynamicValue, cfg tftypes.Value) (*tfprotov6.DynamicValue, *tfprotov6.DynamicValue, []string) {
		t.Helper()
		pl, prior, cfgDV := plan(prior, cfg)
		if len(pl.RequiresReplace) > 0 {
			t.Fatalf("plan replaces: %v", pl.RequiresReplace)
		}
		ap, err := server.ApplyResourceChange(ctx, &tfprotov6.ApplyResourceChangeRequest{TypeName: name, PriorState: prior, PlannedState: pl.PlannedState, Config: cfgDV})
		if err != nil {
			t.Fatal(err)
		}
		return pl.PlannedState, ap.NewState, protoErrors(ap.Diagnostics)
	}

	_, created, errs := apply(nil, config("", "1", true))
	if len(errs) > 0 || str(attrs(created)["secret"]) != "gen-1" {
		t.Fatalf("create: secret=%s errs=%v", str(attrs(created)["secret"]), errs)
	}

	_, disabled, errs := apply(created, config("", "1", false))
	if len(errs) > 0 || str(attrs(disabled)["secret"]) != "gen-1" || str(attrs(disabled)["id"]) != "w1" {
		t.Fatalf("toggle: id=%s secret=%s errs=%v", str(attrs(disabled)["id"]), str(attrs(disabled)["secret"]), errs)
	}

	planned, rotated, errs := apply(disabled, config("", "2", false))
	if attrs(planned)["secret"].IsKnown() {
		t.Errorf("rotation plan keeps the secret known")
	}
	if len(errs) > 0 || str(attrs(rotated)["secret"]) != "rot-2" || str(attrs(rotated)["id"]) != "w1" {
		t.Fatalf("rotate: id=%s secret=%s errs=%v", str(attrs(rotated)["id"]), str(attrs(rotated)["secret"]), errs)
	}

	_, again, errs := apply(rotated, config("", "3", false))
	if len(errs) != 1 || !strings.Contains(errs[0], "24 hours") || !strings.Contains(errs[0], "409") {
		t.Fatalf("second rotation: errs=%v", errs)
	}
	var trig map[string]tftypes.Value
	_ = attrs(again)["secret_rotation_trigger"].As(&trig)
	if str(attrs(again)["secret"]) != "rot-2" || str(trig["v"]) != "2" {
		t.Errorf("failed rotation state: secret=%s trigger=%v, want the prior ones", str(attrs(again)["secret"]), trig)
	}

	// A caller-chosen secret toggles in place and replaces on change
	_, own, errs := apply(nil, config("caller-secret", "", true))
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	if _, toggled, errs := apply(own, config("caller-secret", "", false)); len(errs) > 0 || str(attrs(toggled)["secret"]) != "caller-secret" {
		t.Fatalf("toggle with own secret: %v", errs)
	}
	if pl, _, _ := plan(own, config("other-secret", "", true)); len(pl.RequiresReplace) == 0 {
		t.Errorf("a changed secret plans no replace")
	}

	vr, err := server.ValidateResourceConfig(ctx, &tfprotov6.ValidateResourceConfigRequest{TypeName: name, Config: dynamicValue(t, typ, config("caller-secret", "1", true))})
	if err != nil || len(protoErrors(vr.Diagnostics)) == 0 {
		t.Errorf("secret with secret_rotation_trigger validates: %v", err)
	}
}
