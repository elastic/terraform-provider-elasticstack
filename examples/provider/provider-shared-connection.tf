# A resource-level elasticsearch_connection block replaces the provider-level
# elasticsearch block, so it must be complete. Share the values with locals.
variable "elasticsearch_password" {
  type      = string
  sensitive = true
}

locals {
  es_connection = {
    endpoints = ["https://my-cluster.example.com:9200"]
    username  = "elastic"
    password  = var.elasticsearch_password
  }
}

resource "elasticstack_elasticsearch_security_role" "example" {
  name = "example"

  cluster = ["monitor"]

  elasticsearch_connection {
    endpoints = local.es_connection.endpoints
    username  = local.es_connection.username
    password  = local.es_connection.password
  }
}

# Add per-resource settings, such as a run-as header, on top of the shared values.
resource "elasticstack_elasticsearch_security_api_key" "example" {
  name = "example"

  elasticsearch_connection {
    endpoints = local.es_connection.endpoints
    username  = local.es_connection.username
    password  = local.es_connection.password
    headers = {
      "es-security-runas-user" = "example-user"
    }
  }
}
