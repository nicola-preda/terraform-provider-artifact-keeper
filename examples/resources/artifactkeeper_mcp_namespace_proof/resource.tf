# Prove control of acme.com for the com.acme MCP namespace with a DNS record.
resource "artifactkeeper_mcp_namespace_proof" "acme" {
  namespace = "com.acme"
  method    = "dns"
}

# Publish the challenge with any DNS provider, then verify it with
# artifactkeeper_mcp_namespace_proof_verification
output "acme_mcp_challenge" {
  value = artifactkeeper_mcp_namespace_proof.acme.challenge
}
