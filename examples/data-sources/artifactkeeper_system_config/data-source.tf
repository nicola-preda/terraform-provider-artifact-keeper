# Fail the plan when the instance does not scan with Trivy
data "artifactkeeper_system_config" "this" {}

check "trivy" {
  assert {
    condition     = data.artifactkeeper_system_config.this.trivy_enabled == true
    error_message = "Trivy scanning is off on this instance"
  }
}
