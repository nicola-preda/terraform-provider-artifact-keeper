# Grade the packages of a hosted Debian repository on Debian 12
resource "artifactkeeper_repository_os_release" "debian" {
  repository_key = artifactkeeper_repository.debian_hosted.key
  os_release     = "debian:12"
}
