provider "elasticstack" {
  elasticsearch {}
  kibana {}
}

resource "elasticstack_kibana_alerting_v2_action_policy" "test" {
  name = "On-call"

  matcher = {
    expression = "severity : critical "
  }

  destinations = [
    {
      type = "workflow"
      id   = "wf-1"
    },
  ]
}
