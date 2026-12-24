variable "name" {
  description = "Unique action policy name"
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
  name = var.name

  destinations = [
    {
      type = "workflow"
      id   = elasticstack_kibana_agentbuilder_workflow.test.workflow_id
    },
  ]
}
