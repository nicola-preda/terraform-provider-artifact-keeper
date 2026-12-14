# Refuse upstream objects over 2 GiB and read at most 100 GiB a day from the
# upstream, cached content keeps serving past either limit.
resource "artifactkeeper_repository_upstream_limits" "npm_proxy" {
  repository_key   = artifactkeeper_repository.npm_proxy.key
  max_object_bytes = 2 * 1024 * 1024 * 1024
  bytes_per_day    = 100 * 1024 * 1024 * 1024
}
