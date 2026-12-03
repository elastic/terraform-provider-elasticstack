provider "elasticstack" {
  elasticsearch {}
  kibana {}
}

resource "elasticstack_kibana_alerting_v2_action_policy" "test" {
  name = "On-call"

  grouping = {
    mode   = "per_field"
    fields = [for i in range(17) : "f${i}"]
  }

  destinations = [
    {
      type = "workflow"
      id   = "wf-1"
    },
  ]
}
