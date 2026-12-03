# Serve only what the proxy already holds, never contact the upstream.
resource "artifactkeeper_repository_upstream_mode" "npm_proxy" {
  repository_key = artifactkeeper_repository.npm_proxy.key
  upstream_mode  = "cache_only"
}
