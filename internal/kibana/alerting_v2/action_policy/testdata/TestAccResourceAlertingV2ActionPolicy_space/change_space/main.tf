variable "name" {
  description = "Unique action policy name"
  type        = string
}

variable "action_policy_id" {
  description = "Action policy identifier"
  type        = string
}

variable "space_id" {
  description = "Kibana space the policy is created in"
  type        = string
}

variable "new_space_id" {
  description = "Kibana space the policy is moved to"
  type        = string
}

provider "elasticstack" {
  elasticsearch {}
  kibana {}
}

resource "elasticstack_kibana_space" "test" {
  space_id = var.space_id
  name     = var.space_id
}

resource "elasticstack_kibana_space" "changed" {
  space_id = var.new_space_id
  name     = var.new_space_id
}

resource "elasticstack_kibana_agentbuilder_workflow" "test" {
  space_id = elasticstack_kibana_space.changed.space_id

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
  space_id         = elasticstack_kibana_space.changed.space_id
  action_policy_id = var.action_policy_id
  name             = var.name

  destinations = [
    {
      type = "workflow"
      id   = elasticstack_kibana_agentbuilder_workflow.test.workflow_id
    },
  ]
}
