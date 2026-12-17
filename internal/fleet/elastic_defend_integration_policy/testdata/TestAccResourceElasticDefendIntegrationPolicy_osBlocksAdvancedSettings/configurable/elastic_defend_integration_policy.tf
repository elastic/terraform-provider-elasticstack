variable "policy_name" {
  description = "The integration policy name"
  type        = string
}

variable "windows_malware_mode" {
  type    = string
  default = "prevent"
}

variable "windows_device_control" {
  type    = bool
  default = false
}

variable "mac_malware_mode" {
  description = "When empty, policy.mac is left unconfigured."
  type        = string
  default     = ""
}

variable "advanced_settings" {
  type    = map(string)
  default = null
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
  advanced_settings   = var.advanced_settings

  policy = {
    windows = {
      malware = {
        mode = var.windows_malware_mode
      }
      device_control = var.windows_device_control ? {
        enabled     = true
        usb_storage = "audit"
      } : null
    }
    mac = var.mac_malware_mode == "" ? null : {
      malware = {
        mode = var.mac_malware_mode
      }
    }
  }
}
