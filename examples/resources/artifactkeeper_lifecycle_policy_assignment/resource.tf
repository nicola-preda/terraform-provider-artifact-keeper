# A shared policy with no repository_ids, each repository attaches itself
resource "artifactkeeper_lifecycle_policy" "keep_recent" {
  name        = "keep-recent"
  policy_type = "max_versions"
  config      = jsonencode({ max_versions = 5 })
}

resource "artifactkeeper_lifecycle_policy_assignment" "docker_local" {
  policy_id     = artifactkeeper_lifecycle_policy.keep_recent.id
  repository_id = artifactkeeper_repository.docker_local.id
}
