# Create the IdP group ahead of the first login so it can be granted now.
resource "artifactkeeper_sso_oidc_group" "platform" {
  provider_id = artifactkeeper_sso_oidc.corp.id
  name        = "platform-team"
}

resource "artifactkeeper_permission" "platform_deploy" {
  principal_type = "group"
  principal_id   = artifactkeeper_sso_oidc_group.platform.id
  target_type    = "repository"
  target_id      = artifactkeeper_repository.docker.id
  actions        = ["read", "write"]
}
