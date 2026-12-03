package client

import (
	"encoding/json"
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
