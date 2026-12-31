variable "name" {
  description = "Unique action policy name"
  type        = string
}

variable "action_policy_id" {
  description = "Action policy identifier"
  type        = string
}

variable "kibana_endpoints" {
  description = "Kibana endpoints for the resource-level connection"
  type        = list(string)
}

variable "api_key" {
  type    = string
  default = ""
}

variable "username" {
  type    = string
  default = ""
}

variable "password" {
  type    = string
  default = ""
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

  destinations = [
    {
      type = "workflow"
      id   = elasticstack_kibana_agentbuilder_workflow.test.workflow_id
    },
  ]

  kibana_connection {
    endpoints = var.kibana_endpoints
    insecure  = false
    api_key   = var.api_key != "" ? var.api_key : null
    username  = var.api_key == "" ? var.username : null
    password  = var.api_key == "" ? var.password : null
  }
}
