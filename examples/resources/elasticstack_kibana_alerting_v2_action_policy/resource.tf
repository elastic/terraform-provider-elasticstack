provider "elasticstack" {
  kibana {}
}

resource "elasticstack_kibana_agentbuilder_workflow" "notify_oncall" {
  configuration_yaml = <<-EOT
name: Notify on-call
description: Pages the on-call engineer
enabled: true
triggers:
  - type: manual
steps:
  - name: log_alert
    type: console
    with:
      message: "Alert received"
EOT
}

# A catch-all policy: every alert from every Alerting v2 rule is sent to the
# workflow.
resource "elasticstack_kibana_alerting_v2_action_policy" "oncall" {
  name        = "Notify on-call"
  description = "Sends every Alerting v2 alert to the on-call workflow"

  destinations = [
    {
      type = "workflow"
      id   = elasticstack_kibana_agentbuilder_workflow.notify_oncall.workflow_id
    },
  ]
}

# A targeted policy: alerts from rules routed with the "prod" or "db" tags whose
# host matches web-*, batched per host and sent at most every 15 minutes.
resource "elasticstack_kibana_alerting_v2_action_policy" "prod_web" {
  name        = "Production web hosts"
  description = "Batches production web alerts per host"

  destinations = [
    {
      type = "workflow"
      id   = elasticstack_kibana_agentbuilder_workflow.notify_oncall.workflow_id
    },
  ]

  matcher = {
    tags       = ["prod", "db"]
    expression = "data.host.name : web-*"
  }

  grouping = {
    mode   = "per_field"
    fields = ["data.host.name"]
  }

  throttle = {
    strategy = "time_interval"
    interval = "15m"
  }
}
