# Keep serving a cached package after the upstream deletes it.
resource "artifactkeeper_repository_on_upstream_not_found" "npm_proxy" {
  repository_key        = artifactkeeper_repository.npm_proxy.key
  on_upstream_not_found = "keep"
}
