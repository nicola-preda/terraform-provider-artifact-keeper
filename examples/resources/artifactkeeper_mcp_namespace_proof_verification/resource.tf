resource "artifactkeeper_mcp_namespace_proof" "acme" {
  namespace = "com.acme"
  method    = "dns"
}

# Any DNS provider works, the challenge holds the record's type, name and value
resource "cloudflare_dns_record" "acme_mcp_proof" {
  zone_id = var.cloudflare_zone_id
  type    = artifactkeeper_mcp_namespace_proof.acme.challenge["type"]
  name    = artifactkeeper_mcp_namespace_proof.acme.challenge["name"]
  content = artifactkeeper_mcp_namespace_proof.acme.challenge["value"]
  ttl     = 60
}

# Fails the apply when Artifact Keeper cannot find the record within
# retry_timeout
resource "artifactkeeper_mcp_namespace_proof_verification" "acme" {
  proof_id      = artifactkeeper_mcp_namespace_proof.acme.id
  retry_timeout = "5m"
  triggers      = { record = cloudflare_dns_record.acme_mcp_proof.content }

  depends_on = [cloudflare_dns_record.acme_mcp_proof]
}

variable "cloudflare_zone_id" {
  type = string
}
