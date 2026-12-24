package provider

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// A zip plugin plans the file's hash, installs through the upload, re-plans
// empty, replaces when the content changes and not when the file moves, and
// refuses an upload that no longer matches a configured hash
func TestPluginZipSource(t *testing.T) {
	var uploads int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/plugins/install/zip":
			atomic.AddInt32(&uploads, 1)
			_, _ = w.Write([]byte(`{"plugin_id":"p1","name":"demo","version":"1.0.0","format_key":"demo","message":"ok"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/plugins/p1":
			_, _ = w.Write([]byte(`{"id":"p1","name":"demo","version":"1.0.0","display_name":"Demo","status":"active","plugin_type":"format_handler","installed_at":"2026-12-24T00:00:00Z"}`))
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	t.Setenv("ARTIFACT_KEEPER_ENDPOINT", srv.URL)
	t.Setenv("ARTIFACT_KEEPER_TOKEN", "test-token")

	dir := t.TempDir()
	zipA := filepath.Join(dir, "a.zip")
	if err := os.WriteFile(zipA, []byte("zip one"), 0o600); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte("zip one"))
	hashA := hex.EncodeToString(sum[:])

	ctx := context.Background()
	server, err := providerserver.NewProtocol6WithError(New("test")())()
	if err != nil {
		t.Fatal(err)
	}
	schemas, err := server.GetProviderSchema(ctx, &tfprotov6.GetProviderSchemaRequest{})
	if err != nil {
		t.Fatal(err)
	}
	const name = "artifactkeeper_plugin"
	typ := schemas.ResourceSchemas[name].ValueType()
	provTyp := schemas.Provider.ValueType()
	if conf, err := server.ConfigureProvider(ctx, &tfprotov6.ConfigureProviderRequest{Config: dynamicValue(t, provTyp, nullObject(provTyp, nil))}); err != nil || len(protoErrors(conf.Diagnostics)) > 0 {
		t.Fatalf("ConfigureProvider: %v", err)
	}
	config := func(file string, hash any) tftypes.Value {
		return nullObject(typ, map[string]tftypes.Value{
			"source_zip":      tftypes.NewValue(tftypes.String, file),
			"source_zip_hash": tftypes.NewValue(tftypes.String, hash),
			"enabled":         tftypes.NewValue(tftypes.Bool, true),
		})
	}
	attr := func(dv *tfprotov6.DynamicValue, a string) tftypes.Value {
		v, err := dv.Unmarshal(typ)
		if err != nil {
			t.Fatal(err)
		}
		var m map[string]tftypes.Value
		_ = v.As(&m)
		return m[a]
	}
	plan := func(prior *tfprotov6.DynamicValue, cfg tftypes.Value) *tfprotov6.PlanResourceChangeResponse {
		t.Helper()
		cfgDV := dynamicValue(t, typ, cfg)
		proposed := cfgDV
		if prior == nil {
			prior = dynamicValue(t, typ, tftypes.NewValue(typ, nil))
		} else {
			pv, _ := prior.Unmarshal(typ)
			var pm, cm map[string]tftypes.Value
			_ = pv.As(&pm)
			_ = cfg.As(&cm)
			for k, v := range cm {
				if !v.IsNull() || k == "source_git_url" || k == "config" {
					pm[k] = v
				}
			}
			proposed = dynamicValue(t, typ, tftypes.NewValue(typ, pm))
		}
		p, err := server.PlanResourceChange(ctx, &tfprotov6.PlanResourceChangeRequest{TypeName: name, PriorState: prior, ProposedNewState: proposed, Config: cfgDV})
		if err != nil {
			t.Fatal(err)
		}
		return p
	}

	p := plan(nil, config(zipA, nil))
	if errs := protoErrors(p.Diagnostics); len(errs) > 0 {
		t.Fatalf("plan: %v", errs)
	}
	if !attr(p.PlannedState, "source_zip_hash").Equal(tftypes.NewValue(tftypes.String, hashA)) {
		t.Fatalf("planned hash = %s, want %s", attr(p.PlannedState, "source_zip_hash"), hashA)
	}
	null := dynamicValue(t, typ, tftypes.NewValue(typ, nil))
	apply, err := server.ApplyResourceChange(ctx, &tfprotov6.ApplyResourceChangeRequest{TypeName: name, PriorState: null, PlannedState: p.PlannedState, Config: dynamicValue(t, typ, config(zipA, nil))})
	if err != nil || len(protoErrors(apply.Diagnostics)) > 0 {
		t.Fatalf("apply: %v %v", err, protoErrors(apply.Diagnostics))
	}
	if atomic.LoadInt32(&uploads) != 1 {
		t.Fatalf("uploads = %d", uploads)
	}
	state := apply.NewState

	if p := plan(state, config(zipA, nil)); len(p.RequiresReplace) > 0 || len(protoErrors(p.Diagnostics)) > 0 {
		t.Errorf("unchanged zip: replace %v, errors %v", p.RequiresReplace, protoErrors(p.Diagnostics))
	}

	zipB := filepath.Join(dir, "moved.zip")
	if err := os.WriteFile(zipB, []byte("zip one"), 0o600); err != nil {
		t.Fatal(err)
	}
	if p := plan(state, config(zipB, nil)); len(p.RequiresReplace) > 0 {
		t.Errorf("moved zip replaces: %v", p.RequiresReplace)
	}

	if err := os.WriteFile(zipA, []byte("zip two"), 0o600); err != nil {
		t.Fatal(err)
	}
	p = plan(state, config(zipA, nil))
	if len(p.RequiresReplace) != 1 || !strings.Contains(p.RequiresReplace[0].String(), "source_zip_hash") {
		t.Errorf("changed zip: replace %v, errors %v", p.RequiresReplace, protoErrors(p.Diagnostics))
	}

	// A configured hash plans without reading the file, the upload is checked
	p = plan(nil, config(filepath.Join(dir, "absent.zip"), hashA))
	if errs := protoErrors(p.Diagnostics); len(errs) > 0 {
		t.Fatalf("plan with hash: %v", errs)
	}
	apply, err = server.ApplyResourceChange(ctx, &tfprotov6.ApplyResourceChangeRequest{TypeName: name, PriorState: null, PlannedState: dynamicValue(t, typ, config(zipA, hashA)), Config: dynamicValue(t, typ, config(zipA, hashA))})
	if err != nil {
		t.Fatal(err)
	}
	if errs := protoErrors(apply.Diagnostics); len(errs) != 1 || !strings.Contains(errs[0], "does not match") {
		t.Errorf("mismatched upload: %v", errs)
	}
	if atomic.LoadInt32(&uploads) != 1 {
		t.Errorf("mismatched zip was uploaded")
	}

	if p := plan(nil, nullObject(typ, map[string]tftypes.Value{"source_zip": tftypes.NewValue(tftypes.String, filepath.Join(dir, "absent.zip")), "enabled": tftypes.NewValue(tftypes.Bool, true)})); len(protoErrors(p.Diagnostics)) != 1 {
		t.Errorf("missing file without hash: %v", protoErrors(p.Diagnostics))
	}
}
