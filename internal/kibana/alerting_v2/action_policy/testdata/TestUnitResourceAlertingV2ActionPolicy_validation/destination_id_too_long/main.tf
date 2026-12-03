provider "elasticstack" {
  elasticsearch {}
  kibana {}
}

resource "elasticstack_kibana_alerting_v2_action_policy" "test" {
  name = "On-call"

  destinations = [
    { type = "workflow", id = join("", [for i in range(151) : "a"]) },
  ]
}
