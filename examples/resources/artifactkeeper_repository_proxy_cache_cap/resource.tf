# Cap the proxy cache at 50 GiB, least recently used entries go first.
resource "artifactkeeper_repository_proxy_cache_cap" "npm_proxy" {
  repository_key = artifactkeeper_repository.npm_proxy.key
  cap_bytes      = 50 * 1024 * 1024 * 1024
}
