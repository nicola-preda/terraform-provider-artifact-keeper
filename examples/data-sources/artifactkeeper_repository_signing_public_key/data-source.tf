# The key a repository signs its metadata with, whichever key that is now.
# depends_on defers the read to apply, so a rotation in the same run is seen
data "artifactkeeper_repository_signing_public_key" "apt" {
  repository_id = artifactkeeper_repository.apt_local.id
  depends_on    = [artifactkeeper_repository_signing_config.apt]
}

output "apt_signing_key" {
  value = data.artifactkeeper_repository_signing_public_key.apt.public_key_pem
}
