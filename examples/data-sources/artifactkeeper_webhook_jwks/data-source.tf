# Hand the receiver the keys it verifies v2 webhook signatures with
data "artifactkeeper_webhook_jwks" "this" {}

resource "local_file" "receiver_jwks" {
  filename = "${path.module}/webhook-jwks.json"
  content  = data.artifactkeeper_webhook_jwks.this.jwks
}
