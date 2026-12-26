package provider

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/nicola-preda/terraform-provider-artifact-keeper/internal/client"
)

type recordedLifecycleRequest struct {
	Method string
	Path   string
	Body   map[string]any
}

func runLifecyclePolicyCreate(t *testing.T, enabled types.Bool, ignoreEnabledOnCreate bool) ([]recordedLifecycleRequest, lifecyclePolicyResourceModel) {
	t.Helper()
	ctx := context.Background()

	var requests []recordedLifecycleRequest
	currentEnabled := true

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatal(err)
		}
		var body map[string]any
		if len(raw) > 0 {
			if err := json.Unmarshal(raw, &body); err != nil {
				t.Fatal(err)
			}
		}
		requests = append(requests, recordedLifecycleRequest{
			Method: r.Method,
			Path:   r.URL.Path,
			Body:   body,
		})

		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/admin/lifecycle":
			currentEnabled = true
			if !ignoreEnabledOnCreate {
				if v, ok := body["enabled"].(bool); ok {
					currentEnabled = v
				}
			}
		case r.Method == http.MethodPatch && r.URL.Path == "/api/v1/admin/lifecycle/pol-1":
			if v, ok := body["enabled"].(bool); ok {
				currentEnabled = v
			}
		default:
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
		}

		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(map[string]any{
			"id":             "pol-1",
			"applies_to_all": false,
			"repository_ids": []string{},
			"name":           "expire-old",
			"enabled":        currentEnabled,
			"policy_type":    "max_age_days",
			"config":         map[string]any{"max_age_days": 90},
			"priority":       0,
			"created_at":     "2026-01-01T00:00:00Z",
			"updated_at":     "2026-01-01T00:00:00Z",
		}); err != nil {
			t.Fatal(err)
		}
	}))
	defer srv.Close()

	c, err := client.New(client.Config{Endpoint: srv.URL, Token: "test-token"})
	if err != nil {
		t.Fatal(err)
	}
	res := &lifecyclePolicyResource{client: c}

	var schemaResp resource.SchemaResponse
	res.Schema(ctx, resource.SchemaRequest{}, &schemaResp)
	if schemaResp.Diagnostics.HasError() {
		t.Fatalf("schema diagnostics: %v", schemaResp.Diagnostics)
	}

	plan := tfsdk.Plan{Schema: schemaResp.Schema}
	model := lifecyclePolicyResourceModel{
		RepositoryID:  types.StringNull(),
		AppliesToAll:  types.BoolUnknown(),
		RepositoryIDs: types.SetNull(types.StringType),
		Name:          types.StringValue("expire-old"),
		Description:   types.StringNull(),
		Enabled:       enabled,
		PolicyType:    types.StringValue("max_age_days"),
		Config:        types.StringValue(`{"max_age_days":90}`),
		Priority:      types.Int64Unknown(),
		CronSchedule:  types.StringNull(),
	}
	if diags := plan.Set(ctx, model); diags.HasError() {
		t.Fatalf("plan.Set diagnostics: %v", diags)
	}

	resp := resource.CreateResponse{
		State: tfsdk.State{Schema: schemaResp.Schema},
	}
	res.Create(ctx, resource.CreateRequest{Plan: plan}, &resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("Create diagnostics: %v", resp.Diagnostics)
	}

	var state lifecyclePolicyResourceModel
	if diags := resp.State.Get(ctx, &state); diags.HasError() {
		t.Fatalf("State.Get diagnostics: %v", diags)
	}
	return requests, state
}

func TestLifecyclePolicyCreateEnabledBehavior(t *testing.T) {
	cases := []struct {
		name                  string
		enabled               types.Bool
		ignoreEnabledOnCreate bool
		wantMethods           []string
		wantPostHasEnabled    bool
		wantPostEnabled       bool
		wantStateEnabled      bool
	}{
		{
			name:               "disabled on create supported by server",
			enabled:            types.BoolValue(false),
			wantMethods:        []string{http.MethodPost},
			wantPostHasEnabled: true,
			wantPostEnabled:    false,
			wantStateEnabled:   false,
		},
		{
			name:                  "disabled falls back to patch on pre-1.9 server",
			enabled:               types.BoolValue(false),
			ignoreEnabledOnCreate: true,
			wantMethods:           []string{http.MethodPost, http.MethodPatch},
			wantPostHasEnabled:    true,
			wantPostEnabled:       false,
			wantStateEnabled:      false,
		},
		{
			name:               "enabled on create",
			enabled:            types.BoolValue(true),
			wantMethods:        []string{http.MethodPost},
			wantPostHasEnabled: true,
			wantPostEnabled:    true,
			wantStateEnabled:   true,
		},
		{
			name:               "omitted when unknown",
			enabled:            types.BoolUnknown(),
			wantMethods:        []string{http.MethodPost},
			wantPostHasEnabled: false,
			wantStateEnabled:   true,
		},
		{
			name:               "omitted when null",
			enabled:            types.BoolNull(),
			wantMethods:        []string{http.MethodPost},
			wantPostHasEnabled: false,
			wantStateEnabled:   true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			reqs, state := runLifecyclePolicyCreate(t, tc.enabled, tc.ignoreEnabledOnCreate)

			if len(reqs) != len(tc.wantMethods) {
				t.Fatalf("got %d requests (%v), want %d (%v)", len(reqs), reqs, len(tc.wantMethods), tc.wantMethods)
			}
			for i, wantMethod := range tc.wantMethods {
				if reqs[i].Method != wantMethod {
					t.Fatalf("request[%d].Method = %s, want %s", i, reqs[i].Method, wantMethod)
				}
			}

			gotEnabled, hasEnabled := reqs[0].Body["enabled"]
			if hasEnabled != tc.wantPostHasEnabled {
				t.Fatalf("POST body enabled present = %v, want %v (body: %v)", hasEnabled, tc.wantPostHasEnabled, reqs[0].Body)
			}
			if tc.wantPostHasEnabled && gotEnabled != tc.wantPostEnabled {
				t.Fatalf("POST body enabled = %v, want %v", gotEnabled, tc.wantPostEnabled)
			}

			if len(reqs) > 1 {
				if patchEnabled, ok := reqs[1].Body["enabled"].(bool); !ok || patchEnabled != tc.wantStateEnabled {
					t.Fatalf("PATCH body enabled = %v, want %v", reqs[1].Body["enabled"], tc.wantStateEnabled)
				}
			}

			if state.Enabled.ValueBool() != tc.wantStateEnabled {
				t.Fatalf("state.Enabled = %v, want %v", state.Enabled.ValueBool(), tc.wantStateEnabled)
			}
		})
	}
}

func TestLifecyclePolicySingleRepoIDsProjection(t *testing.T) {
	ctx := context.Background()
	const repo1 = "ac24b74b-368e-41c8-b15a-e1822d5d0a6c"

	var currentRepoIDs []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatal(err)
		}
		var body map[string]any
		if len(raw) > 0 {
			if err := json.Unmarshal(raw, &body); err != nil {
				t.Fatal(err)
			}
		}

		switch r.Method {
		case http.MethodPost, http.MethodPatch:
			if id, ok := body["repository_id"].(string); ok && id != "" {
				currentRepoIDs = []string{id}
			} else if ids, ok := body["repository_ids"].([]any); ok {
				currentRepoIDs = make([]string, 0, len(ids))
				for _, v := range ids {
					if s, ok := v.(string); ok {
						currentRepoIDs = append(currentRepoIDs, s)
					}
				}
			}
		case http.MethodGet:
			// return currentRepoIDs
		default:
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
		}

		// Simulate migration 233's trigger: repository_id is populated iff count(*) == 1.
		var projectedRepoID any
		if len(currentRepoIDs) == 1 {
			projectedRepoID = currentRepoIDs[0]
		}

		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(map[string]any{
			"id":             "pol-1",
			"repository_id":  projectedRepoID,
			"applies_to_all": false,
			"repository_ids": currentRepoIDs,
			"name":           "raw-dev-max-age",
			"enabled":        true,
			"policy_type":    "max_age_days",
			"config":         map[string]any{"max_age_days": 7},
			"priority":       0,
			"created_at":     "2026-01-01T00:00:00Z",
			"updated_at":     "2026-01-01T00:00:00Z",
		}); err != nil {
			t.Fatal(err)
		}
	}))
	defer srv.Close()

	c, err := client.New(client.Config{Endpoint: srv.URL, Token: "test-token"})
	if err != nil {
		t.Fatal(err)
	}
	res := &lifecyclePolicyResource{client: c}

	var schemaResp resource.SchemaResponse
	res.Schema(ctx, resource.SchemaRequest{}, &schemaResp)
	if schemaResp.Diagnostics.HasError() {
		t.Fatalf("schema diagnostics: %v", schemaResp.Diagnostics)
	}

	makeSet := func(vals ...string) types.Set {
		s, d := types.SetValueFrom(ctx, types.StringType, vals)
		if d.HasError() {
			t.Fatalf("SetValueFrom: %v", d)
		}
		return s
	}

	baseModel := func(repoID types.String, repoIDs types.Set) lifecyclePolicyResourceModel {
		return lifecyclePolicyResourceModel{
			RepositoryID:  repoID,
			AppliesToAll:  types.BoolUnknown(),
			RepositoryIDs: repoIDs,
			Name:          types.StringValue("raw-dev-max-age"),
			Description:   types.StringNull(),
			Enabled:       types.BoolValue(true),
			PolicyType:    types.StringValue("max_age_days"),
			Config:        types.StringValue(`{"max_age_days":7}`),
			Priority:      types.Int64Unknown(),
			CronSchedule:  types.StringNull(),
		}
	}

	t.Run("create with single repository_ids keeps repository_id null", func(t *testing.T) {
		plan := tfsdk.Plan{Schema: schemaResp.Schema}
		if d := plan.Set(ctx, baseModel(types.StringNull(), makeSet(repo1))); d.HasError() {
			t.Fatalf("plan.Set: %v", d)
		}
		resp := resource.CreateResponse{State: tfsdk.State{Schema: schemaResp.Schema}}
		res.Create(ctx, resource.CreateRequest{Plan: plan}, &resp)
		if resp.Diagnostics.HasError() {
			t.Fatalf("Create diagnostics: %v", resp.Diagnostics)
		}

		var state lifecyclePolicyResourceModel
		if d := resp.State.Get(ctx, &state); d.HasError() {
			t.Fatalf("State.Get: %v", d)
		}
		if !state.RepositoryID.IsNull() {
			t.Fatalf("state.RepositoryID = %s, want null", state.RepositoryID)
		}

		// Subsequent Read (refresh) must also keep repository_id null.
		readResp := resource.ReadResponse{State: tfsdk.State{Schema: schemaResp.Schema}}
		res.Read(ctx, resource.ReadRequest{State: resp.State}, &readResp)
		if readResp.Diagnostics.HasError() {
			t.Fatalf("Read diagnostics: %v", readResp.Diagnostics)
		}
		var refreshed lifecyclePolicyResourceModel
		if d := readResp.State.Get(ctx, &refreshed); d.HasError() {
			t.Fatalf("Read State.Get: %v", d)
		}
		if !refreshed.RepositoryID.IsNull() {
			t.Fatalf("refreshed.RepositoryID = %s, want null", refreshed.RepositoryID)
		}
	})

	t.Run("update shrinking repository_ids to one repo keeps repository_id null", func(t *testing.T) {
		currentRepoIDs = []string{repo1, "00000000-0000-0000-0000-000000000002"}
		planModel := baseModel(types.StringNull(), makeSet(repo1))
		planModel.ID = types.StringValue("pol-1")

		plan := tfsdk.Plan{Schema: schemaResp.Schema}
		if d := plan.Set(ctx, planModel); d.HasError() {
			t.Fatalf("plan.Set: %v", d)
		}
		resp := resource.UpdateResponse{State: tfsdk.State{Schema: schemaResp.Schema}}
		res.Update(ctx, resource.UpdateRequest{Plan: plan, Config: tfsdk.Config{Schema: schemaResp.Schema, Raw: plan.Raw}}, &resp)
		if resp.Diagnostics.HasError() {
			t.Fatalf("Update diagnostics: %v", resp.Diagnostics)
		}

		var state lifecyclePolicyResourceModel
		if d := resp.State.Get(ctx, &state); d.HasError() {
			t.Fatalf("State.Get: %v", d)
		}
		if !state.RepositoryID.IsNull() {
			t.Fatalf("state.RepositoryID = %s, want null", state.RepositoryID)
		}
	})

	t.Run("update with repository_ids unset leaves the assignments alone", func(t *testing.T) {
		other := "00000000-0000-0000-0000-000000000002"
		currentRepoIDs = []string{repo1}
		cfgModel := baseModel(types.StringNull(), types.SetNull(types.StringType))
		cfg := tfsdk.Plan{Schema: schemaResp.Schema}
		if d := cfg.Set(ctx, cfgModel); d.HasError() {
			t.Fatalf("config.Set: %v", d)
		}
		// The plan carries the state's copy, taken before an assignment was detached
		planModel := baseModel(types.StringNull(), makeSet(repo1, other))
		planModel.ID = types.StringValue("pol-1")
		plan := tfsdk.Plan{Schema: schemaResp.Schema}
		if d := plan.Set(ctx, planModel); d.HasError() {
			t.Fatalf("plan.Set: %v", d)
		}
		resp := resource.UpdateResponse{State: tfsdk.State{Schema: schemaResp.Schema}}
		res.Update(ctx, resource.UpdateRequest{Plan: plan, Config: tfsdk.Config{Schema: schemaResp.Schema, Raw: cfg.Raw}}, &resp)
		if resp.Diagnostics.HasError() {
			t.Fatalf("Update diagnostics: %v", resp.Diagnostics)
		}
		if len(currentRepoIDs) != 1 || currentRepoIDs[0] != repo1 {
			t.Fatalf("assignments = %v, want only %s, the unconfigured set must not be sent", currentRepoIDs, repo1)
		}
	})

	t.Run("create and import-style read preserve repository_id when configured or imported", func(t *testing.T) {
		plan := tfsdk.Plan{Schema: schemaResp.Schema}
		if d := plan.Set(ctx, baseModel(types.StringValue(repo1), types.SetUnknown(types.StringType))); d.HasError() {
			t.Fatalf("plan.Set: %v", d)
		}
		resp := resource.CreateResponse{State: tfsdk.State{Schema: schemaResp.Schema}}
		res.Create(ctx, resource.CreateRequest{Plan: plan}, &resp)
		if resp.Diagnostics.HasError() {
			t.Fatalf("Create diagnostics: %v", resp.Diagnostics)
		}
		var state lifecyclePolicyResourceModel
		if d := resp.State.Get(ctx, &state); d.HasError() {
			t.Fatalf("State.Get: %v", d)
		}
		if state.RepositoryID.ValueString() != repo1 {
			t.Fatalf("state.RepositoryID = %s, want %s", state.RepositoryID, repo1)
		}

		// ImportState passes only ID with Name/RepositoryID null.
		importState := tfsdk.State{Schema: schemaResp.Schema}
		if d := importState.Set(ctx, lifecyclePolicyResourceModel{
			ID:            types.StringValue("pol-1"),
			RepositoryIDs: types.SetNull(types.StringType),
		}); d.HasError() {
			t.Fatalf("importState.Set: %v", d)
		}
		readResp := resource.ReadResponse{State: tfsdk.State{Schema: schemaResp.Schema}}
		res.Read(ctx, resource.ReadRequest{State: importState}, &readResp)
		if readResp.Diagnostics.HasError() {
			t.Fatalf("Read diagnostics: %v", readResp.Diagnostics)
		}
		var imported lifecyclePolicyResourceModel
		if d := readResp.State.Get(ctx, &imported); d.HasError() {
			t.Fatalf("Read State.Get: %v", d)
		}
		if imported.RepositoryID.ValueString() != repo1 {
			t.Fatalf("imported.RepositoryID = %s, want %s", imported.RepositoryID, repo1)
		}
	})
}
