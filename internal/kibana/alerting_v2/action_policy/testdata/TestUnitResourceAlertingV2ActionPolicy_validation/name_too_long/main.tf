provider "elasticstack" {
  elasticsearch {}
  kibana {}
}

resource "elasticstack_kibana_alerting_v2_action_policy" "test" {
  name = join("", [for i in range(257) : "a"])

  destinations = [
    {
      type = "workflow"
      id   = "wf-1"
    },
  ]
}
