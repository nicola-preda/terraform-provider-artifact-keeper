# An OIDC provider managed by another team, to pre-provision a group on it
data "artifactkeeper_sso_oidc" "corp" {
  name = "corp-idp"
}

resource "artifactkeeper_sso_oidc_group" "platform" {
  provider_id = data.artifactkeeper_sso_oidc.corp.id
  name        = "platform"
}
