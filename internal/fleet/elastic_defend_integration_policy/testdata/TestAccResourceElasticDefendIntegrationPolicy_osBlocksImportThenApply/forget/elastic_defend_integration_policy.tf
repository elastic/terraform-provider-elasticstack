variable "policy_name" {
  description = "The integration policy name"
  type        = string
}

provider "elasticstack" {
  elasticsearch {}
  kibana {}
}

resource "elasticstack_fleet_agent_policy" "test" {
  name      = "${var.policy_name}-agent-policy"
  namespace = "default"
}

# Drop the Defend policy from state without deleting it, so the next step can
# import it into a different configuration.
removed {
  from = elasticstack_fleet_elastic_defend_integration_policy.test

  lifecycle {
    destroy = false
  }
}
