provider "elasticstack" {
  elasticsearch {}
  kibana {}
}

resource "elasticstack_kibana_alerting_v2_action_policy" "test" {
  action_policy_id = "on call"
  name             = "On-call"

  destinations = [
    {
      type = "workflow"
      id   = "wf-1"
    },
  ]
}
