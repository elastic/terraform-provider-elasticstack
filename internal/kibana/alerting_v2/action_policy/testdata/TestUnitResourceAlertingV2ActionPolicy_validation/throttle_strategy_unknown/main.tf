provider "elasticstack" {
  elasticsearch {}
  kibana {}
}

resource "elasticstack_kibana_alerting_v2_action_policy" "test" {
  name = "On-call"

  throttle = {
    strategy = "exponential"
  }

  destinations = [
    {
      type = "workflow"
      id   = "wf-1"
    },
  ]
}
