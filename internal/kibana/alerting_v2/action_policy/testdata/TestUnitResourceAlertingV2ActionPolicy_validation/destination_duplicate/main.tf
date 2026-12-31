provider "elasticstack" {
  elasticsearch {}
  kibana {}
}

resource "elasticstack_kibana_alerting_v2_action_policy" "test" {
  name = "On-call"

  destinations = [
    { type = "workflow", id = "wf-1" },
    { type = "workflow", id = "wf-1" },
  ]
}
