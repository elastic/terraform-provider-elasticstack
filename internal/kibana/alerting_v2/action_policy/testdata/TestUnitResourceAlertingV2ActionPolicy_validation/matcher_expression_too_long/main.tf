provider "elasticstack" {
  elasticsearch {}
  kibana {}
}

resource "elasticstack_kibana_alerting_v2_action_policy" "test" {
  name = "On-call"

  matcher = {
    expression = format("%04097d", 0)
  }

  destinations = [
    {
      type = "workflow"
      id   = "wf-1"
    },
  ]
}
