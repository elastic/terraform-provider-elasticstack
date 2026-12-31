provider "elasticstack" {
  elasticsearch {}
  kibana {}
}

resource "elasticstack_kibana_alerting_v2_action_policy" "test" {
  name = "On-call"

  grouping = {
    mode   = "all"
    fields = ["data.host.name"]
  }

  destinations = [
    {
      type = "workflow"
      id   = "wf-1"
    },
  ]
}
