provider "elasticstack" {
  elasticsearch {}
  kibana {}
}

resource "elasticstack_kibana_alerting_v2_action_policy" "test" {
  name = "On-call"

  matcher = {
    tags = [join("", [for i in range(129) : "a"])]
  }

  destinations = [
    {
      type = "workflow"
      id   = "wf-1"
    },
  ]
}
