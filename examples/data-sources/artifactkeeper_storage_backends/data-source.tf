# Put the repository on S3 when the instance has it, else on the filesystem
data "artifactkeeper_storage_backends" "this" {}

resource "artifactkeeper_repository" "blobs" {
  key             = "blobs"
  name            = "blobs"
  format          = "generic"
  repo_type       = "local"
  storage_backend = contains(data.artifactkeeper_storage_backends.this.backends, "s3") ? "s3" : "filesystem"
}
