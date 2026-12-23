package provider

import (
	"context"
	"encoding/json"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// nullObject is a value of typ with every attribute null except set
func nullObject(typ tftypes.Type, set map[string]tftypes.Value) tftypes.Value {
	vals := map[string]tftypes.Value{}
	for name, at := range typ.(tftypes.Object).AttributeTypes {
		vals[name] = tftypes.NewValue(at, nil)
	}
	for name, v := range set {
		vals[name] = v
	}
	return tftypes.NewValue(typ, vals)
}

func dynamicValue(t *testing.T, typ tftypes.Type, v tftypes.Value) *tfprotov6.DynamicValue {
	t.Helper()
	dv, err := tfprotov6.NewDynamicValue(typ, v)
	if err != nil {
		t.Fatal(err)
	}
	return &dv
}

func protoErrors(diags []*tfprotov6.Diagnostic) []string {
	var out []string
	for _, d := range diags {
		if d.Severity == tfprotov6.DiagnosticSeverityError {
			out = append(out, d.Summary+": "+d.Detail)
		}
	}
	return out
}

func uploadSize(t *testing.T, typ tftypes.Type, dv *tfprotov6.DynamicValue) tftypes.Value {
	t.Helper()
	v, err := dv.Unmarshal(typ)
	if err != nil {
		t.Fatal(err)
	}
	var attrs map[string]tftypes.Value
	if err := v.As(&attrs); err != nil {
		t.Fatal(err)
	}
	return attrs["max_upload_size_bytes"]
}

// A configuration that still sets the deprecated max_upload_size_bytes
// validates with a warning, plans and applies without error, never sends its
// value (the body carries the server's own) and re-plans empty
func TestSystemSettingsDeprecatedUploadSize(t *testing.T) {
	const serverLimit = 10737418240
	var mu sync.Mutex
	var posts []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/admin/settings" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
			return
		}
		if r.Method == http.MethodPost {
			raw, _ := io.ReadAll(r.Body)
			var body map[string]any
			if err := json.Unmarshal(raw, &body); err != nil {
				t.Errorf("POST body: %v", err)
			}
			mu.Lock()
			posts = append(posts, body)
			mu.Unlock()
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"storage_backend":"filesystem","storage_path":"/data","environment":"dev","max_upload_size_bytes":10737418240,"retention_days":30,"audit_retention_days":0,"backup_retention_count":10,"edge_stale_threshold_minutes":5,"build_retention_days":0,"build_retention_keep_last":0}`)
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
	const name = "artifactkeeper_system_settings"
	typ := schemas.ResourceSchemas[name].ValueType()
	provTyp := schemas.Provider.ValueType()

	conf, err := server.ConfigureProvider(ctx, &tfprotov6.ConfigureProviderRequest{Config: dynamicValue(t, provTyp, nullObject(provTyp, nil))})
	if err != nil || len(protoErrors(conf.Diagnostics)) > 0 {
		t.Fatalf("ConfigureProvider: %v %v", err, protoErrors(conf.Diagnostics))
	}

	config := nullObject(typ, map[string]tftypes.Value{"max_upload_size_bytes": tftypes.NewValue(tftypes.Number, big.NewFloat(1))})
	configDV := dynamicValue(t, typ, config)

	val, err := server.ValidateResourceConfig(ctx, &tfprotov6.ValidateResourceConfigRequest{TypeName: name, Config: configDV})
	if err != nil || len(protoErrors(val.Diagnostics)) > 0 {
		t.Fatalf("ValidateResourceConfig: %v %v", err, protoErrors(val.Diagnostics))
	}
	warned := false
	for _, d := range val.Diagnostics {
		warned = warned || (d.Severity == tfprotov6.DiagnosticSeverityWarning && strings.Contains(d.Detail, "no longer accept"))
	}
	if !warned {
		t.Errorf("no deprecation warning: %+v", val.Diagnostics)
	}

	plan, err := server.PlanResourceChange(ctx, &tfprotov6.PlanResourceChangeRequest{
		TypeName:         name,
		PriorState:       dynamicValue(t, typ, tftypes.NewValue(typ, nil)),
		ProposedNewState: configDV,
		Config:           configDV,
	})
	if err != nil || len(protoErrors(plan.Diagnostics)) > 0 {
		t.Fatalf("PlanResourceChange: %v %v", err, protoErrors(plan.Diagnostics))
	}
	if got := uploadSize(t, typ, plan.PlannedState); !got.Equal(tftypes.NewValue(tftypes.Number, big.NewFloat(1))) {
		t.Fatalf("planned max_upload_size_bytes = %s, want 1", got)
	}

	apply, err := server.ApplyResourceChange(ctx, &tfprotov6.ApplyResourceChangeRequest{
		TypeName:       name,
		PriorState:     dynamicValue(t, typ, tftypes.NewValue(typ, nil)),
		PlannedState:   plan.PlannedState,
		Config:         configDV,
		PlannedPrivate: plan.PlannedPrivate,
	})
	if err != nil || len(protoErrors(apply.Diagnostics)) > 0 {
		t.Fatalf("ApplyResourceChange: %v %v", err, protoErrors(apply.Diagnostics))
	}
	if len(posts) != 1 {
		t.Fatalf("POSTs = %d, want 1", len(posts))
	}
	if got := posts[0]["max_upload_size_bytes"]; got != float64(serverLimit) {
		t.Fatalf("POST max_upload_size_bytes = %v, want the server's %d, the configured value must not be sent", got, serverLimit)
	}

	read, err := server.ReadResource(ctx, &tfprotov6.ReadResourceRequest{TypeName: name, CurrentState: apply.NewState, Private: apply.Private})
	if err != nil || len(protoErrors(read.Diagnostics)) > 0 {
		t.Fatalf("ReadResource: %v %v", err, protoErrors(read.Diagnostics))
	}
	if got := uploadSize(t, typ, read.NewState); !got.Equal(tftypes.NewValue(tftypes.Number, big.NewFloat(1))) {
		t.Fatalf("read max_upload_size_bytes = %s, want the configured 1 kept", got)
	}

	replan, err := server.PlanResourceChange(ctx, &tfprotov6.PlanResourceChangeRequest{
		TypeName:         name,
		PriorState:       read.NewState,
		ProposedNewState: read.NewState,
		Config:           configDV,
		PriorPrivate:     read.Private,
	})
	if err != nil || len(protoErrors(replan.Diagnostics)) > 0 {
		t.Fatalf("re-plan: %v %v", err, protoErrors(replan.Diagnostics))
	}
	prior, _ := read.NewState.Unmarshal(typ)
	planned, _ := replan.PlannedState.Unmarshal(typ)
	if !planned.Equal(prior) {
		t.Fatalf("re-plan not empty: %s", planned)
	}

	// Dropping it from the configuration plans the server's value again
	unset := dynamicValue(t, typ, nullObject(typ, nil))
	drop, err := server.PlanResourceChange(ctx, &tfprotov6.PlanResourceChangeRequest{
		TypeName:         name,
		PriorState:       read.NewState,
		ProposedNewState: read.NewState,
		Config:           unset,
		PriorPrivate:     read.Private,
	})
	if err != nil || len(protoErrors(drop.Diagnostics)) > 0 {
		t.Fatalf("plan without it: %v %v", err, protoErrors(drop.Diagnostics))
	}
	if got := uploadSize(t, typ, drop.PlannedState); got.IsKnown() {
		t.Fatalf("max_upload_size_bytes = %s after removal, want unknown", got)
	}
}
