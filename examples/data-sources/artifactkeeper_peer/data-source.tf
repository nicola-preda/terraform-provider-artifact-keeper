# A peer registered elsewhere, to subscribe it to a repository from here
data "artifactkeeper_peer" "eu" {
  name = "eu-west"
}

resource "artifactkeeper_peer_repository_subscription" "eu_releases" {
  peer_id       = data.artifactkeeper_peer.eu.id
  repository_id = artifactkeeper_repository.releases.id
}
