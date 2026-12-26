# An outbound webhook. Requires an admin token to create. Only is_enabled and
# secret_rotation_trigger change in place, any other change replaces the
# webhook
resource "artifactkeeper_webhook" "ci_notify" {
  name   = "ci-notify"
  url    = "https://hooks.example.com/artifact-keeper"
  events = ["artifact_uploaded", "build_failed"]
  secret = var.webhook_secret

  payload_template = "slack"

  headers = {
    "X-Environment" = "production"
  }

  is_enabled = true
}

variable "webhook_secret" {
  type      = string
  sensitive = true
}

# A server-generated secret, rotated in place by changing
# secret_rotation_trigger. The new secret lands in secret, the old one is still
# accepted for 24 hours and a second rotation inside that window is refused
resource "artifactkeeper_webhook" "audit" {
  name                    = "audit-feed"
  url                     = "https://audit.example.com/artifact-keeper"
  events                  = ["artifact_uploaded"]
  secret_rotation_trigger = { generation = "2027-01" }
}

output "audit_webhook_secret" {
  value     = artifactkeeper_webhook.audit.secret
  sensitive = true
}
