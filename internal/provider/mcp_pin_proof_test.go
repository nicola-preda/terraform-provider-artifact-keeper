package provider

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// protoHarness drives one resource type through the protocol, as core does
type protoHarness struct {
	t      *testing.T
	ctx    context.Context
	server tfprotov6.ProviderServer
	name   string
	typ    tftypes.Type
}

func newProtoHarness(t *testing.T, endpoint, name string) *protoHarness {
	t.Helper()
	t.Setenv("ARTIFACT_KEEPER_ENDPOINT", endpoint)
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
	return &protoHarness{t: t, ctx: ctx, server: server, name: name, typ: schemas.ResourceSchemas[name].ValueType()}
}

func (h *protoHarness) config(set map[string]tftypes.Value) tftypes.Value {
	return nullObject(h.typ, set)
}

func (h *protoHarness) attrs(dv *tfprotov6.DynamicValue) map[string]tftypes.Value {
	h.t.Helper()
	v, err := dv.Unmarshal(h.typ)
	if err != nil {
		h.t.Fatal(err)
	}
	if v.IsNull() {
		return nil
	}
	var out map[string]tftypes.Value
	if err := v.As(&out); err != nil {
		h.t.Fatal(err)
	}
	return out
}

func protoStr(v tftypes.Value) string {
	var s string
	_ = v.As(&s)
	return s
}

// apply plans cfg over prior (nil for a create) and applies it, returning
// the plan, the new state and the apply diagnostics
func (h *protoHarness) apply(prior *tfprotov6.DynamicValue, cfg tftypes.Value) (*tfprotov6.PlanResourceChangeResponse, *tfprotov6.DynamicValue, []*tfprotov6.Diagnostic) {
	h.t.Helper()
	cfgDV := dynamicValue(h.t, h.typ, cfg)
	proposed := cfgDV
	if prior != nil {
		p := h.attrs(prior)
		for k, v := range h.attrs(cfgDV) {
			if !v.IsNull() {
				p[k] = v
			}
		}
		proposed = dynamicValue(h.t, h.typ, tftypes.NewValue(h.typ, p))
	} else {
		prior = dynamicValue(h.t, h.typ, tftypes.NewValue(h.typ, nil))
	}
	pl, err := h.server.PlanResourceChange(h.ctx, &tfprotov6.PlanResourceChangeRequest{TypeName: h.name, PriorState: prior, ProposedNewState: proposed, Config: cfgDV})
	if err != nil || len(protoErrors(pl.Diagnostics)) > 0 {
		h.t.Fatalf("plan: %v %v", err, protoErrors(pl.Diagnostics))
	}
	ap, err := h.server.ApplyResourceChange(h.ctx, &tfprotov6.ApplyResourceChangeRequest{TypeName: h.name, PriorState: prior, PlannedState: pl.PlannedState, Config: cfgDV})
	if err != nil {
		h.t.Fatal(err)
	}
	return pl, ap.NewState, ap.Diagnostics
}

func (h *protoHarness) read(state *tfprotov6.DynamicValue) (*tfprotov6.DynamicValue, []*tfprotov6.Diagnostic) {
	h.t.Helper()
	rd, err := h.server.ReadResource(h.ctx, &tfprotov6.ReadResourceRequest{TypeName: h.name, CurrentState: state})
	if err != nil || len(protoErrors(rd.Diagnostics)) > 0 {
		h.t.Fatalf("read: %v %v", err, protoErrors(rd.Diagnostics))
	}
	return rd.NewState, rd.Diagnostics
}

func (h *protoHarness) destroy(state *tfprotov6.DynamicValue) {
	h.t.Helper()
	null := dynamicValue(h.t, h.typ, tftypes.NewValue(h.typ, nil))
	del, err := h.server.ApplyResourceChange(h.ctx, &tfprotov6.ApplyResourceChangeRequest{TypeName: h.name, PriorState: state, PlannedState: null, Config: null})
	if err != nil || len(protoErrors(del.Diagnostics)) > 0 {
		h.t.Fatalf("destroy: %v %v", err, protoErrors(del.Diagnostics))
	}
}

func warnings(diags []*tfprotov6.Diagnostic) []string {
	var out []string
	for _, d := range diags {
		if d.Severity == tfprotov6.DiagnosticSeverityWarning {
			out = append(out, d.Summary)
		}
	}
	return out
}

// fakeMcpCatalog serves one catalog name with its pins
type fakeMcpCatalog struct {
	mu    sync.Mutex
	pins  []map[string]any
	calls []string
	t     *testing.T
}

func (f *fakeMcpCatalog) item() map[string]any {
	return map[string]any{"id": "name-1", "name": "io.github.acme/weather", "status": "pending", "pins": f.pins}
}

func (f *fakeMcpCatalog) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	p := strings.TrimPrefix(r.URL.Path, "/api/v1/repositories/mcp-remote/mcp/catalog")
	f.calls = append(f.calls, r.Method+" "+p)
	w.Header().Set("Content-Type", "application/json")
	switch {
	case r.Method == http.MethodPost && p == "/pins":
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body["name"] != "io.github.acme/weather" {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error":"not in the catalog"}`))
			return
		}
		reason, _ := body["reason"].(string)
		if reason == "" {
			reason = defaultMcpPinReason
		}
		var pin map[string]any
		for _, x := range f.pins {
			if x["version"] == body["version"] {
				pin = x
			}
		}
		if pin == nil {
			pin = map[string]any{"id": "pin-" + body["version"].(string), "version": body["version"]}
			f.pins = append(f.pins, pin)
		}
		pin["status"], pin["evaluationReason"], pin["contentDrift"] = "approved", reason, nil
		_ = json.NewEncoder(w).Encode(map[string]any{"item": f.item(), "ingestError": "upstream unreachable"})
	case r.Method == http.MethodGet && p == "/servers/io.github.acme/weather":
		_ = json.NewEncoder(w).Encode(f.item())
	case r.Method == http.MethodPost && strings.HasSuffix(p, "/reopen"):
		for _, x := range f.pins {
			if "/"+x["id"].(string)+"/reopen" == p {
				x["status"] = "review"
			}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"item": f.item()})
	default:
		f.t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		w.WriteHeader(http.StatusNotFound)
	}
}

func TestRepositoryMcpPin(t *testing.T) {
	fake := &fakeMcpCatalog{t: t}
	srv := httptest.NewServer(fake)
	defer srv.Close()
	h := newProtoHarness(t, srv.URL, "artifactkeeper_repository_mcp_pin")
	cfg := func(reason string) tftypes.Value {
		set := map[string]tftypes.Value{
			"repository_key": tftypes.NewValue(tftypes.String, "mcp-remote"),
			"name":           tftypes.NewValue(tftypes.String, "io.github.acme/weather"),
			"version":        tftypes.NewValue(tftypes.String, "1.2.0"),
		}
		if reason != "" {
			set["reason"] = tftypes.NewValue(tftypes.String, reason)
		}
		return h.config(set)
	}

	_, created, diags := h.apply(nil, cfg(""))
	if errs := protoErrors(diags); len(errs) > 0 {
		t.Fatal(errs)
	}
	if w := warnings(diags); len(w) != 1 || !strings.Contains(w[0], "ingest deferred") {
		t.Errorf("create warnings = %v, want the deferred ingest", w)
	}
	a := h.attrs(created)
	if protoStr(a["id"]) != "pin-1.2.0" || protoStr(a["catalog_id"]) != "name-1" || protoStr(a["status"]) != "approved" || !a["reason"].IsNull() {
		t.Fatalf("created = %v", a)
	}

	// The default reason the server records reads back as unset
	if read, _ := h.read(created); h.attrs(read) == nil || !h.attrs(read)["reason"].IsNull() {
		t.Errorf("read after create: %v", h.attrs(read))
	}

	pl, updated, diags := h.apply(created, cfg("vetted"))
	if len(pl.RequiresReplace) > 0 || len(protoErrors(diags)) > 0 || protoStr(h.attrs(updated)["reason"]) != "vetted" {
		t.Fatalf("reason update: replace=%v errs=%v", pl.RequiresReplace, protoErrors(diags))
	}

	// Upstream content drift keeps the pin in state with a warning
	fake.pins[0]["status"], fake.pins[0]["contentDrift"] = "review", map[string]any{"storedSha256": "a", "upstreamSha256": "b"}
	read, diags := h.read(updated)
	if h.attrs(read) == nil || protoStr(h.attrs(read)["status"]) != "review" || len(warnings(diags)) != 1 {
		t.Fatalf("drifted pin: state=%v warnings=%v", h.attrs(read), warnings(diags))
	}

	// Reopened or blocked without drift drops out of state
	fake.pins[0]["contentDrift"] = nil
	if read, _ := h.read(updated); h.attrs(read) != nil {
		t.Errorf("reopened pin stays in state")
	}

	fake.pins[0]["status"] = "approved"
	h.destroy(updated)
	if fake.pins[0]["status"] != "review" || fake.calls[len(fake.calls)-1] != "POST /pin-1.2.0/reopen" {
		t.Errorf("destroy did not reopen: %v", fake.calls)
	}

	imp, err := h.server.ImportResourceState(h.ctx, &tfprotov6.ImportResourceStateRequest{TypeName: h.name, ID: "mcp-remote/io.github.acme/weather@1.2.0"})
	if err != nil || len(protoErrors(imp.Diagnostics)) > 0 {
		t.Fatalf("import: %v %v", err, protoErrors(imp.Diagnostics))
	}
	a = h.attrs(imp.ImportedResources[0].State)
	if protoStr(a["repository_key"]) != "mcp-remote" || protoStr(a["name"]) != "io.github.acme/weather" || protoStr(a["version"]) != "1.2.0" {
		t.Errorf("import state = %v", a)
	}
	for _, bad := range []string{"mcp-remote", "mcp-remote/weather@1", "mcp-remote/io.github.acme/weather", "mcp-remote/io.github.acme/weather@"} {
		if imp, _ := h.server.ImportResourceState(h.ctx, &tfprotov6.ImportResourceStateRequest{TypeName: h.name, ID: bad}); len(protoErrors(imp.Diagnostics)) == 0 {
			t.Errorf("import %q accepted", bad)
		}
	}
}

// fakeProofs answers verify with failed until okAfter checks, then verified
type fakeProofs struct {
	mu      sync.Mutex
	checks  int
	okAfter int
	status  string
}

func (f *fakeProofs) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	switch r.URL.Path {
	case "/api/v1/admin/mcp/namespace-proofs/p1/verify":
		f.checks++
		f.status = "failed"
		if f.okAfter > 0 && f.checks >= f.okAfter {
			f.status = "verified"
		}
	case "/api/v1/admin/mcp/namespace-proofs/p1":
	default:
		w.WriteHeader(http.StatusNotFound)
		return
	}
	out := map[string]any{"id": "p1", "namespace": "com.acme", "domain": "acme.com", "method": "dns", "status": f.status, "created_at": "2026-12-26T00:00:00Z"}
	if f.status == "verified" {
		out["verified_at"] = "2026-12-26T00:01:00Z"
	} else {
		out["last_error"] = "no TXT record at _ak-mcp-proof.acme.com"
	}
	_ = json.NewEncoder(w).Encode(out)
}

func TestMcpNamespaceProofVerification(t *testing.T) {
	defer func(d time.Duration) { proofVerifyInterval = d }(proofVerifyInterval)
	proofVerifyInterval = time.Millisecond
	fake := &fakeProofs{okAfter: 3}
	srv := httptest.NewServer(fake)
	defer srv.Close()
	h := newProtoHarness(t, srv.URL, "artifactkeeper_mcp_namespace_proof_verification")
	cfg := func(timeout string) tftypes.Value {
		set := map[string]tftypes.Value{"proof_id": tftypes.NewValue(tftypes.String, "p1")}
		if timeout != "" {
			set["retry_timeout"] = tftypes.NewValue(tftypes.String, timeout)
		}
		return h.config(set)
	}

	_, verified, diags := h.apply(nil, cfg(""))
	if errs := protoErrors(diags); len(errs) > 0 || fake.checks != 3 {
		t.Fatalf("verify with retries: checks=%d errs=%v", fake.checks, errs)
	}
	a := h.attrs(verified)
	if protoStr(a["status"]) != "verified" || protoStr(a["namespace"]) != "com.acme" || protoStr(a["retry_timeout"]) != "2m" {
		t.Errorf("verified state = %v", a)
	}
	if read, _ := h.read(verified); h.attrs(read) == nil {
		t.Errorf("verified proof dropped from state")
	}

	// A re-check that fails drops it, so the next apply verifies again
	fake.status = "failed"
	if read, _ := h.read(verified); h.attrs(read) != nil {
		t.Errorf("failed proof stays in state")
	}

	fake.checks, fake.okAfter = 0, 0
	_, _, diags = h.apply(nil, cfg("0s"))
	if errs := protoErrors(diags); len(errs) != 1 || !strings.Contains(errs[0], "no TXT record") || fake.checks != 1 {
		t.Errorf("failing check: checks=%d errs=%v", fake.checks, errs)
	}

	cfgDV := dynamicValue(t, h.typ, cfg("soon"))
	if vr, _ := h.server.ValidateResourceConfig(h.ctx, &tfprotov6.ValidateResourceConfigRequest{TypeName: h.name, Config: cfgDV}); len(protoErrors(vr.Diagnostics)) == 0 {
		t.Errorf("retry_timeout soon accepted")
	}
}
