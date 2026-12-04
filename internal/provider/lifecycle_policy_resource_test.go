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
