variable "name" {
  description = "Unique action policy name"
  type        = string
}

variable "action_policy_id" {
  description = "Action policy identifier"
  type        = string
}

variable "enabled" {
  description = "Whether the action policy is enabled"
  type        = bool
  default     = true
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
  enabled          = var.enabled

  destinations = [
    {
      type = "workflow"
      id   = elasticstack_kibana_agentbuilder_workflow.test.workflow_id
    },
  ]
}
