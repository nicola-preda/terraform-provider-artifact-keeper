data "artifactkeeper_sso_ldap" "corp" {
  name = "corp-ad"
}

output "ldap_server" {
  value = data.artifactkeeper_sso_ldap.corp.server_url
}
