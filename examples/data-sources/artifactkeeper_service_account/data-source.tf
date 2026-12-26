# A service account created outside this configuration, by the name it was created with
data "artifactkeeper_service_account" "deploy" {
  name = "deploy"
}

resource "artifactkeeper_service_account_token" "ci" {
  service_account_id = data.artifactkeeper_service_account.deploy.id
  name               = "ci"
  scopes             = ["read:artifacts", "write:artifacts"]
}
