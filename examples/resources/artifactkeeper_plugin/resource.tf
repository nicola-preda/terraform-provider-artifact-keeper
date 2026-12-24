# Install a WASM format plugin from git, enabled, with config.
resource "artifactkeeper_plugin" "cyclonedx" {
  source_git_url = "https://github.com/artifact-keeper/plugin-cyclonedx.git"
  source_git_ref = "v1.2.0"
  enabled        = true

  config = jsonencode({
    strict_mode = true
    max_depth   = 5
  })
}

# Install a plugin package from a zip next to the module. Changing the file's
# content reinstalls the plugin, moving the file does not
resource "artifactkeeper_plugin" "unity" {
  source_zip = "${path.module}/plugins/unity-format-plugin-v1.0.0-a1.zip"
  enabled    = true
}

# With source_zip_hash set, plans work where the zip is absent (the zip is
# built or downloaded in CI before apply), the upload is checked against it
resource "artifactkeeper_plugin" "internal" {
  source_zip      = "${path.module}/build/internal-format.zip"
  source_zip_hash = var.internal_format_zip_sha256
  enabled         = true
}
