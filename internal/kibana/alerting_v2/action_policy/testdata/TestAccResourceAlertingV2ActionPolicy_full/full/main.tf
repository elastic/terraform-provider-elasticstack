variable "tags" {
  description = "Routing tags the policy matches"
  type        = list(string)
}

variable "name" {
  description = "Unique action policy name"
  type        = string
}

variable "action_policy_id" {
  description = "Action policy identifier"
  type        = string
}

provider "elasticstack" {
  elasticsearch {}
  kibana {}
}

resource "elasticstack_kibana_agentbuilder_workflow" "test" {
  configuration_yaml = <<-EOT
name: ${var.name} workflow
description: Destination for the action policy acceptance test
enabled: true
triggers:
  - type: manual
steps:
  - name: log_alert
    type: console
    with:
      message: "alert received"
EOT
}

resource "elasticstack_kibana_alerting_v2_action_policy" "test" {
  action_policy_id = var.action_policy_id
  name             = var.name
  description      = "Routes production database alerts to the on-call workflow"

  destinations = [
    {
      type = "workflow"
      id   = elasticstack_kibana_agentbuilder_workflow.test.workflow_id
    },
  ]

  matcher = {
    tags       = var.tags
    expression = "data.host.name : web-*"
  }

  grouping = {
    mode   = "per_field"
    fields = ["host.name", "service.name"]
  }

  throttle = {
    strategy = "time_interval"
    interval = "15m"
  }
}
