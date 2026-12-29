provider "elasticstack" {
  elasticsearch {}
  kibana {}
}

resource "elasticstack_fleet_integration" "test_integration_breaking_changes" {
  name     = "aws"
  version  = "6.21.0"
  space_id = "default"
  force    = true
}
