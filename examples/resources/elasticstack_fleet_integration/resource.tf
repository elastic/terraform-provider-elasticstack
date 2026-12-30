provider "elasticstack" {
  kibana {}
}

resource "elasticstack_fleet_integration" "test_integration" {
  name    = "tcp"
  version = "1.16.0"
  force   = true
}

# Pin an older, non-latest version of another package.
resource "elasticstack_fleet_integration" "pinned_older_version" {
  name    = "nginx"
  version = "1.1.0"

  # Requires Kibana 9.6+. Setting this attribute, even to false, is rejected on older servers.
  allow_outdated_version = true
}

# Upgrade across a version that lists breaking changes in the package changelog.
resource "elasticstack_fleet_integration" "breaking_upgrade" {
  name     = "aws"
  version  = "7.1.7"
  space_id = "default"

  # Requires Kibana 9.5.7+. Setting this attribute, even to false, is rejected on older servers.
  acknowledge_breaking_changes = true
}
