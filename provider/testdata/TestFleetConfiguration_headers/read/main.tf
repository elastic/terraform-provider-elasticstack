variable "endpoint" {
  type = string
}

variable "fleet_headers" {
  type    = map(string)
  default = null
}

provider "elasticstack" {
  elasticsearch {}
  kibana {
    endpoints = [var.endpoint]
    headers = {
      "cf-access-token" = "xyz"
    }
  }
  fleet {
    headers = var.fleet_headers
  }
}

data "elasticstack_fleet_enrollment_tokens" "test" {}

data "elasticstack_kibana_spaces" "all" {}
