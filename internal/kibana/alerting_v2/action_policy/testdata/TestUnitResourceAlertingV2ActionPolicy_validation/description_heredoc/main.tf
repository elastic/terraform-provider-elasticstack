provider "elasticstack" {
  elasticsearch {}
  kibana {}
}

resource "elasticstack_kibana_alerting_v2_action_policy" "test" {
  name        = "On-call"
  description = <<-EOT
    Pages the on-call engineer
  EOT

  destinations = [
    {
      type = "workflow"
      id   = "wf-1"
    },
  ]
}
