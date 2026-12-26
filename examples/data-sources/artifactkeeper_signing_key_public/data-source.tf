# The public half of a key, for a client keyring
data "artifactkeeper_signing_key_public" "apt" {
  id = artifactkeeper_signing_key.apt.id
}

resource "local_file" "apt_keyring" {
  filename = "${path.module}/artifact-keeper.asc"
  content  = data.artifactkeeper_signing_key_public.apt.public_key_pem
}
