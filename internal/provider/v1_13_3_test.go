package provider

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/nicola-preda/terraform-provider-artifact-keeper/internal/client"
)

func TestApiTokenDecodesRepoRestriction(t *testing.T) {
	cases := []struct {
		name, body   string
		wantSelector string
		wantIDs      types.Set
	}{
		{"older server", `{"id":"a"}`, "", types.SetNull(types.StringType)},
		{"no restriction", `{"id":"a","repo_selector":null,"repository_ids":[]}`, "null", types.SetValueMust(types.StringType, nil)},
		{"selector", `{"id":"a","repo_selector":{"match_formats":["npm"]},"repository_ids":["r1"]}`, `{"match_formats":["npm"]}`, types.SetValueMust(types.StringType, []attr.Value{types.StringValue("r1")})},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var tok client.ApiToken
			if err := json.Unmarshal([]byte(tc.body), &tok); err != nil {
				t.Fatal(err)
			}
			if string(tok.RepoSelector) != tc.wantSelector {
				t.Errorf("repo_selector = %q, want %q", tok.RepoSelector, tc.wantSelector)
			}
			m, diags := apiTokenToModel(context.Background(), &tok)
			if diags.HasError() {
				t.Fatal(diags)
			}
			if !m.RepositoryIDs.Equal(tc.wantIDs) {
				t.Errorf("repository_ids = %s, want %s", m.RepositoryIDs, tc.wantIDs)
			}
			u, diags := userApiTokenToModel(context.Background(), &tok, "u")
			if diags.HasError() {
				t.Fatal(diags)
			}
			if !u.RepositoryIDs.Equal(tc.wantIDs) {
				t.Errorf("user token repository_ids = %s, want %s", u.RepositoryIDs, tc.wantIDs)
			}
		})
	}
}

func TestTokenRepoSelector(t *testing.T) {
	configured := types.StringValue(`{ "match_formats": ["npm"] }`)
	cases := []struct {
		name  string
		prior types.String
		got   json.RawMessage
		want  types.String
	}{
		{"older server keeps prior", configured, nil, configured},
		{"same selector keeps prior", configured, json.RawMessage(`{"match_formats":["npm"]}`), configured},
		{"changed selector", configured, json.RawMessage(`{"match_formats":["docker"]}`), types.StringValue(`{"match_formats":["docker"]}`)},
		{"imported", types.StringNull(), json.RawMessage(`{"match_formats":["npm"]}`), types.StringValue(`{"match_formats":["npm"]}`)},
		{"no selector", configured, json.RawMessage(`null`), types.StringNull()},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tokenRepoSelector(tc.prior, tc.got); !got.Equal(tc.want) {
				t.Errorf("repo_selector = %s, want %s", got, tc.want)
			}
		})
	}
}

func TestOsReleaseToModel(t *testing.T) {
	rel := "debian:12"
	m := osReleaseToModel("deb", &client.OsRelease{OsRelease: &rel})
	if m.ID.ValueString() != "deb" || m.RepositoryKey.ValueString() != "deb" || m.OsRelease.ValueString() != "debian:12" {
		t.Errorf("model = %+v", m)
	}
	if m := osReleaseToModel("deb", &client.OsRelease{}); !m.OsRelease.IsNull() {
		t.Errorf("os_release = %s, want null when cleared", m.OsRelease)
	}
	body, err := json.Marshal(client.OsRelease{})
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != `{"os_release":null}` {
		t.Errorf("clear body = %s, want an explicit null", body)
	}
}

func TestOsReleasePattern(t *testing.T) {
	for _, ok := range []string{"debian:12", "ubuntu:24.04", "alpine:edge", "amzn:2023"} {
		if !osReleasePattern.MatchString(ok) {
			t.Errorf("%q refused", ok)
		}
	}
	for _, bad := range []string{"debian", "debian:", ":12", "Debian:12", "debian 12"} {
		if osReleasePattern.MatchString(bad) {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestServiceAccountTokenDecodesRepoRestriction(t *testing.T) {
	cases := []struct {
		name, body   string
		wantSelector string
		wantIDs      *[]string
	}{
		{"server leaves them out", `{"id":"a"}`, "", nil},
		{"no restriction", `{"id":"a","repo_selector":null,"repository_ids":[]}`, "null", &[]string{}},
		{"restricted", `{"id":"a","repo_selector":{"match_formats":["npm"]},"repository_ids":["r1"]}`, `{"match_formats":["npm"]}`, &[]string{"r1"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var tok client.ServiceAccountToken
			if err := json.Unmarshal([]byte(tc.body), &tok); err != nil {
				t.Fatal(err)
			}
			if string(tok.RepoSelector) != tc.wantSelector {
				t.Errorf("repo_selector = %q, want %q", tok.RepoSelector, tc.wantSelector)
			}
			if (tok.RepositoryIDs == nil) != (tc.wantIDs == nil) || (tok.RepositoryIDs != nil && !sameStrings(*tok.RepositoryIDs, *tc.wantIDs)) {
				t.Errorf("repository_ids = %v, want %v", tok.RepositoryIDs, tc.wantIDs)
			}
		})
	}
}

func TestTokenRepositoryIDs(t *testing.T) {
	ctx := context.Background()
	list := func(ids ...string) types.List {
		vals := make([]attr.Value, len(ids))
		for i, id := range ids {
			vals[i] = types.StringValue(id)
		}
		return types.ListValueMust(types.StringType, vals)
	}
	null := types.ListNull(types.StringType)
	cases := []struct {
		name  string
		prior types.List
		got   *[]string
		want  types.List
	}{
		{"older server keeps prior", list("r1", "r2"), nil, list("r1", "r2")},
		{"same ids in another order keep prior", list("r1", "r2"), &[]string{"r2", "r1"}, list("r1", "r2")},
		{"changed ids", list("r1"), &[]string{"r3"}, list("r3")},
		{"imported", null, &[]string{"r1"}, list("r1")},
		{"imported without restriction", null, &[]string{}, null},
		{"configured empty list kept", list(), &[]string{}, list()},
		{"restriction gone", list("r1"), &[]string{}, list()},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, diags := tokenRepositoryIDs(ctx, tc.prior, tc.got)
			if diags.HasError() {
				t.Fatal(diags)
			}
			if !got.Equal(tc.want) {
				t.Errorf("repository_ids = %s, want %s", got, tc.want)
			}
		})
	}
}
