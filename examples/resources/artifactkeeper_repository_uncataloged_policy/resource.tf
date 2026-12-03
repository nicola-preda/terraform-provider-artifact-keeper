# Count artifacts no scanner could catalog as assessed instead of failing the grade.
resource "artifactkeeper_repository_uncataloged_policy" "firmware" {
  repository_key     = artifactkeeper_repository.firmware.key
  uncataloged_policy = "warn"
}
