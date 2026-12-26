package client

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

// The MCP settings ride flat on the repository object, an unset one is left
// out (it is refused on a non-MCP repository) and an empty list still clears
func TestRepositoryMcpSettingsWireShape(t *testing.T) {
	empty := []string{}
	policy := "open"
	body, err := json.Marshal(UpdateRepositoryRequest{McpSettings: McpSettings{
		McpPackagePolicy: &policy,
		McpServerDeny:    &empty,
	}})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(body), `{"mcp_package_policy":"open","mcp_server_deny":[]}`; got != want {
		t.Errorf("update body = %s, want %s", got, want)
	}

	var repo Repository
	in := `{"key":"m","format":"mcp","mcp_package_policy":"own-repos","mcp_namespace_allow":["com.acme"],"curation_source_repo_id":"r1","virtual_member_fallback":"strict"}`
	if err := json.Unmarshal([]byte(in), &repo); err != nil {
		t.Fatal(err)
	}
	if repo.McpPackagePolicy == nil || *repo.McpPackagePolicy != "own-repos" {
		t.Errorf("mcp_package_policy = %v", repo.McpPackagePolicy)
	}
	if repo.McpNamespaceAllow == nil || len(*repo.McpNamespaceAllow) != 1 {
		t.Errorf("mcp_namespace_allow = %v", repo.McpNamespaceAllow)
	}
	if repo.McpServerDeny != nil {
		t.Errorf("absent mcp_server_deny decoded as %v", *repo.McpServerDeny)
	}
	if repo.CurationSourceRepoID == nil || *repo.VirtualMemberFallback != "strict" {
		t.Errorf("curation_source_repo_id / virtual_member_fallback not decoded")
	}
}

// The 1.13 Remote fields are left out unless set, and an empty forwarded list
// still goes out as [] because that is how it is turned off
func TestRepositoryRemoteFieldsWireShape(t *testing.T) {
	body, err := json.Marshal(UpdateRepositoryRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != `{}` {
		t.Errorf("empty update body = %s, want {}", body)
	}
	off := false
	none := []string{}
	body, err = json.Marshal(UpdateRepositoryRequest{ComposerUpstreamSearch: &off, GenericForwardedQueryParams: &none})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(body), `{"composer_upstream_search":false,"generic_forwarded_query_params":[]}`; got != want {
		t.Errorf("update body = %s, want %s", got, want)
	}

	var repo Repository
	if err := json.Unmarshal([]byte(`{"key":"g","generic_forwarded_query_params":[]}`), &repo); err != nil {
		t.Fatal(err)
	}
	if repo.GenericForwardedQueryParams == nil || repo.ComposerUpstreamSearch != nil {
		t.Errorf("decoded %v / %v", repo.GenericForwardedQueryParams, repo.ComposerUpstreamSearch)
	}
}

// DELETE answers 202 with a job, the row goes a moment later
func TestDeleteRepositoryWaitsForTheJob(t *testing.T) {
	var polls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodDelete && r.URL.Path == "/api/v1/repositories/gone":
			w.WriteHeader(http.StatusAccepted)
			_, _ = w.Write([]byte(`{"id":"j1","status":"pending","phase":"queued"}`))
		case r.Method == http.MethodDelete && r.URL.Path == "/api/v1/repositories/bad":
			w.WriteHeader(http.StatusAccepted)
			_, _ = w.Write([]byte(`{"id":"j2","status":"running","phase":"collect"}`))
		case r.Method == http.MethodDelete && r.URL.Path == "/api/v1/repositories/old":
			w.WriteHeader(http.StatusNoContent)
		case r.URL.Path == "/api/v1/repository-deletions/j1":
			if polls.Add(1) < 3 {
				_, _ = w.Write([]byte(`{"id":"j1","status":"running","phase":"delete_rows"}`))
				return
			}
			_, _ = w.Write([]byte(`{"id":"j1","status":"running","phase":"purge"}`))
		case r.URL.Path == "/api/v1/repository-deletions/j2":
			_, _ = w.Write([]byte(`{"id":"j2","status":"failed","phase":"delete_rows","error_summary":"boom"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	c, err := New(Config{Endpoint: srv.URL, Token: "x"})
	if err != nil {
		t.Fatal(err)
	}
	if err := c.DeleteRepository(context.Background(), "gone"); err != nil {
		t.Fatalf("gone: %v", err)
	}
	if n := polls.Load(); n != 3 {
		t.Fatalf("gone: %d polls, want 3", n)
	}
	if err := c.DeleteRepository(context.Background(), "bad"); err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("bad: want the job error, got %v", err)
	}
	if err := c.DeleteRepository(context.Background(), "old"); err != nil {
		t.Fatalf("old: %v", err)
	}
}
