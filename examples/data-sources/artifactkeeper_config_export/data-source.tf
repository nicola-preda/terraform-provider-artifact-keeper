# A read-only snapshot of two repositories' settings, for a drift review
data "artifactkeeper_config_export" "releases" {
  repositories = ["maven-releases", "npm-releases"]
}

output "releases_config" {
  value = jsondecode(data.artifactkeeper_config_export.releases.document)
}
