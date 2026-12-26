# The entity ID to register Artifact Keeper under on the IdP side
data "artifactkeeper_sso_saml" "okta" {
  name = "okta"
}

output "sp_entity_id" {
  value = data.artifactkeeper_sso_saml.okta.sp_entity_id
}
