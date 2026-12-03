# Serve stale cached bodies for up to a day while the upstream is down.
resource "artifactkeeper_repository_stale_if_error_grace" "npm_proxy" {
  repository_key               = artifactkeeper_repository.npm_proxy.key
  stale_if_error_grace_seconds = 86400
}
