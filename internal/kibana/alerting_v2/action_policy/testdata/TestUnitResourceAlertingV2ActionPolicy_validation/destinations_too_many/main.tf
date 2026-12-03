provider "elasticstack" {
  elasticsearch {}
  kibana {}
}

resource "elasticstack_kibana_alerting_v2_action_policy" "test" {
  name = "On-call"

  destinations = [for i in range(11) : { type = "workflow", id = "wf-${i}" }]
}
