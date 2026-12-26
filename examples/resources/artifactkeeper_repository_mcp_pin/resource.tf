resource "artifactkeeper_repository" "mcp_remote" {
  key          = "mcp-remote"
  name         = "MCP registry"
  format       = "mcp"
  repo_type    = "remote"
  upstream_url = "https://registry.modelcontextprotocol.io"
}

# Approve one version of a server the catalog already lists
resource "artifactkeeper_repository_mcp_pin" "everything" {
  repository_key = artifactkeeper_repository.mcp_remote.key
  name           = "io.github.modelcontextprotocol/server-everything"
  version        = "2.5.0"
  reason         = "reviewed by the platform team"
}
