provider "elasticstack" {
  elasticsearch {}
  kibana {}
}

resource "elasticstack_fleet_integration" "test_integration_breaking_changes" {
  name                         = "aws"
  version                      = "7.1.7"
  space_id                     = "default"
  force                        = true
  acknowledge_breaking_changes = false
}
