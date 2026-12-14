# A local Docker repository.
resource "artifactkeeper_repository" "docker_local" {
  key       = "docker-local"
  name      = "Docker (local)"
  format    = "docker"
  repo_type = "local"
}

# A remote (pull-through cache) npm repository, publicly readable.
resource "artifactkeeper_repository" "npm_proxy" {
  key          = "npm-remote"
  name         = "npm (proxy)"
  format       = "npm"
  repo_type    = "remote"
  upstream_url = "https://registry.npmjs.org"
  is_public    = true
  quota_bytes  = 53687091200 # 50 GiB
}

# A Debian remote that proxies only bookworm main/amd64, with curation enforced.
resource "artifactkeeper_repository" "debian_proxy" {
  key          = "debian-remote"
  name         = "Debian (proxy)"
  format       = "debian"
  repo_type    = "remote"
  upstream_url = "https://deb.debian.org/debian"

  quarantine_enabled          = true
  quarantine_duration_minutes = 60

  curation_enabled        = true
  curation_default_action = "review"

  debian = {
    distribution_paths = ["bookworm"]
    components         = ["main"]
    architectures      = ["amd64"]
  }
}

# A hosted MCP registry whose servers may only ship npm packages from npm-local.
resource "artifactkeeper_repository" "mcp" {
  key                 = "mcp-local"
  name                = "MCP servers"
  format              = "mcp"
  repo_type           = "local"
  mcp_package_policy  = "own-repos"
  mcp_package_repos   = { npm = "npm-local" }
  mcp_namespace_allow = ["com.acme"]
  mcp_server_deny     = ["com.evil/*"]
}

# A Generic proxy of go.dev/dl that forwards ?mode=json, so the release index
# comes through instead of the HTML page.
resource "artifactkeeper_repository" "go_dl" {
  key                            = "go-dl"
  name                           = "Go downloads"
  format                         = "generic"
  repo_type                      = "remote"
  upstream_url                   = "https://go.dev/dl/"
  generic_forwarded_query_params = ["mode", "include"]
}

# Import an existing repository by its key:
#   terraform import artifactkeeper_repository.docker_local docker-local
