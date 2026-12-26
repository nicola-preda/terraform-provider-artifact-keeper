# A virtual npm repository whose members come from different modules. Leave
# members unset on the virtual repository, it would remove these
resource "artifactkeeper_repository" "npm_virtual" {
  key       = "npm"
  name      = "npm"
  format    = "npm"
  repo_type = "virtual"
}

# Hosted packages resolve first
resource "artifactkeeper_repository_virtual_member" "npm_local" {
  repository_key = artifactkeeper_repository.npm_virtual.key
  member_key     = artifactkeeper_repository.npm_local.key
  priority       = 1
}

# Without a priority the member goes after the current ones
resource "artifactkeeper_repository_virtual_member" "npmjs" {
  repository_key = artifactkeeper_repository.npm_virtual.key
  member_key     = artifactkeeper_repository.npmjs_remote.key
  depends_on     = [artifactkeeper_repository_virtual_member.npm_local]
}
