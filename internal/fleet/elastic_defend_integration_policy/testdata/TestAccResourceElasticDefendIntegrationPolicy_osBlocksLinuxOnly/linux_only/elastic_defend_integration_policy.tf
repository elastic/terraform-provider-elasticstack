variable "policy_name" {
  description = "The integration policy name"
  type        = string
}

variable "linux_malware_mode" {
  type    = string
  default = "prevent"
}

provider "elasticstack" {
  elasticsearch {}
  kibana {}
}

resource "elasticstack_fleet_agent_policy" "test" {
  name      = "${var.policy_name}-agent-policy"
  namespace = "default"
}

resource "elasticstack_fleet_elastic_defend_integration_policy" "test" {
  name                = var.policy_name
  namespace           = "default"
  agent_policy_id     = elasticstack_fleet_agent_policy.test.policy_id
  enabled             = true
  integration_version = "8.14.0"
  preset              = "EDRComplete"

  policy = {
    linux = {
      malware = {
        mode = var.linux_malware_mode
      }
    }
  }
}
