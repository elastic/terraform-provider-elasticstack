---
layout: ""
page_title: "Provider: Elasticstack"
description: |-
  The Elasticstack provider provides the resources to interact with Elastic stack products.
---

# Elasticstack Provider

The Elasticstack provider provides the resources to interact with Elastic stack products, including:
* Elastic Stack (Self managed, Elastic Cloud hosted, ECK managed)
* Elasticsearch Serverless (API authentication only)


It is recommended to setup at least minimum security, https://www.elastic.co/guide/en/elasticsearch/reference/current/security-minimal-setup.html
in order to interact with the Elasticsearch and be able to use the provider's full capabilities

The provider uses Terraform [protocol version 6](https://developer.hashicorp.com/terraform/plugin/terraform-plugin-protocol#protocol-version-6) that is compatible with Terraform CLI version 1.0 and later.

## Authentication

The Elasticstack provider offers few different ways of providing credentials for authentication.
The following methods are supported:

* Static credentials
* Environment variables
* Each `elasticsearch` resource supports an `elasticsearch_connection` block, allowing use of the same provider to configure many different clusters at the same time

A resource-level `elasticsearch_connection` or `kibana_connection` block **replaces**, rather than merges with, the provider-level `elasticsearch` or `kibana` (and `fleet`) block for that resource. Nothing is inherited from the provider-level block, so the connection block must be complete: its own `endpoints` plus credentials. A block that only sets, for example, `headers` fails with a "client not configured" error.

Environment variables (for example `ELASTICSEARCH_ENDPOINTS`, `ELASTICSEARCH_USERNAME` and `KIBANA_ENDPOINT`) **override** the corresponding fields of a connection block when set, rather than acting only as a fallback (`ELASTICSEARCH_BEARER_TOKEN`, `ELASTICSEARCH_ES_CLIENT_AUTHENTICATION` and `ELASTICSEARCH_CA_FINGERPRINT` do so only when non-empty). A connection block is therefore only self-contained when the matching environment variables are unset. `KIBANA_ENDPOINT` yields to the URL configured in `kibana_connection` only when `TF_ELASTICSTACK_PREFER_CONFIGURED_KIBANA_ENDPOINT` is set to `true`.

To avoid repeating the same values across resources, share them with a Terraform `locals` block. Per-resource settings, such as an `es-security-runas-user` header, can be added on top of the shared values:

```terraform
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
```


### Static credentials

#### Elasticsearch

Default static credentials can be provided by adding the `username`, `password` and `endpoints` in the `elasticsearch` block:

```terraform
terraform {
  required_version = ">= 1.0.0"
  required_providers {
    elasticstack = {
      source  = "elastic/elasticstack"
      version = "~> 0.16"
    }
  }
}

provider "elasticstack" {
  elasticsearch {
    username  = "elastic"
    password  = "changeme"
    endpoints = ["http://localhost:9200"]
  }
}
```

Alternatively an `api_key` can be specified instead of `username` and `password`:

```terraform
provider "elasticstack" {
  elasticsearch {
    api_key   = "base64encodedapikeyhere=="
    endpoints = ["http://localhost:9200"]
  }
}
```

Or a `bearer_token` can be used for JWT-based authentication:

```terraform
provider "elasticstack" {
  elasticsearch {
    bearer_token = "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9..."
    endpoints    = ["http://localhost:9200"]
  }
}
```

#### Kibana

Default static credentials can be provided by adding the `username`, `password` and `endpoints` in the `kibana` block:

```terraform
provider "elasticstack" {
  kibana {
    username  = "elastic"
    password  = "changeme"
    endpoints = ["http://localhost:5601"]
  }
}
```

If no credentials are supplied the provider will fall back to using those provided in the `elasticsearch` block.

### Environment Variables

The provider configuration can be specified through environment variables.

For Elasticsearch resources, you can use the following variables:
- `ELASTICSEARCH_USERNAME` - The username to use for Elasticsearch authentication
- `ELASTICSEARCH_PASSWORD` - The password to use for Elasticsearch authentication
- `ELASTICSEARCH_ENDPOINTS` - A comma separated list of Elasticsearch hosts to connect to
- `ELASTICSEARCH_API_KEY` - An Elasticsearch API key to use instead of `ELASTICSEARCH_USERNAME` and `ELASTICSEARCH_PASSWORD`
- `ELASTICSEARCH_BEARER_TOKEN` - A bearer token to use for Elasticsearch authorization header.
- `ELASTICSEARCH_ES_CLIENT_AUTHENTICATION` - The shared secret for the Elasticsearch authorization header.
- `ELASTICSEARCH_CA_FINGERPRINT` - SHA-256 hex fingerprint (64 hexadecimal characters, no colons or separators) of the server TLS certificate used to pin the connection instead of a full CA chain.

Kibana resources will re-use any Elasticsearch credentials specified, these may be overridden with the following variables:
- `KIBANA_USERNAME` - The username to use for Kibana authentication
- `KIBANA_PASSWORD` - The password to use for Kibana authentication
- `KIBANA_ENDPOINT` - The Kibana host to connect to
- `KIBANA_API_KEY` - An Elasticsearch API key to use instead of `KIBANA_USERNAME` and `KIBANA_PASSWORD`
- `KIBANA_BEARER_TOKEN` - A bearer token to use for Kibana authorization header

Fleet resources will re-use any Kibana or Elasticsearch credentials specified, and send the Kibana `headers` on Fleet requests unless an explicit Fleet endpoint (`fleet.endpoint` or `FLEET_ENDPOINT`) is set. Configuring `fleet.headers` replaces the inherited headers (it does not merge), and `{}` sends none. Credentials may be overridden with the following variables:
- `FLEET_USERNAME` - The username to use for Fleet authentication
- `FLEET_PASSWORD` - The password to use for Fleet authentication
- `FLEET_ENDPOINT` - The Kibana host to connect to. ** Note the Fleet API is hosted within Kibana. This must be a Kibana HTTP host **
- `FLEET_API_KEY` - API key to use for authentication to Fleet
- `FLEET_BEARER_TOKEN` - A bearer token to use for Fleet authorization header

```terraform
provider "elasticstack" {
  elasticsearch {}
  kibana {}
}
```


### Per resource credentials

See docs related to the specific resources.


## Example Usage

```terraform
terraform {
  required_version = ">= 1.0.0"
  required_providers {
    elasticstack = {
      source  = "elastic/elasticstack"
      version = "~> 0.16"
    }
  }
}

provider "elasticstack" {
  elasticsearch {
    username  = "elastic"
    password  = "changeme"
    endpoints = ["http://localhost:9200"]
  }
}
```

<!-- schema generated by tfplugindocs -->
## Schema

### Optional

- `elasticsearch` (Block List) Elasticsearch connection configuration block. (see [below for nested schema](#nestedblock--elasticsearch))
- `fleet` (Block List) Fleet connection configuration block. (see [below for nested schema](#nestedblock--fleet))
- `kibana` (Block List) Kibana connection configuration block. (see [below for nested schema](#nestedblock--kibana))

<a id="nestedblock--elasticsearch"></a>
### Nested Schema for `elasticsearch`

Optional:

- `api_key` (String, Sensitive) API Key to use for authentication to Elasticsearch
- `bearer_token` (String, Sensitive) Bearer Token to use for authentication to Elasticsearch
- `ca_data` (String) PEM-encoded custom Certificate Authority certificate
- `ca_file` (String) Path to a custom Certificate Authority certificate
- `ca_fingerprint` (String) SHA-256 hex fingerprint (64 hexadecimal characters, no colons or separators) of the server TLS certificate used to pin the connection instead of a full CA chain
- `cert_data` (String) PEM encoded certificate for client auth
- `cert_file` (String) Path to a file containing the PEM encoded certificate for client auth
- `endpoints` (List of String, Sensitive) A list of endpoints where the terraform provider will point to, this must include the http(s) schema and port number.
- `es_client_authentication` (String, Sensitive) ES Client Authentication field to be used with the JWT token
- `headers` (Map of String, Sensitive) A list of headers to be sent with each request to Elasticsearch.
- `insecure` (Boolean) Disable TLS certificate validation
- `key_data` (String, Sensitive) PEM encoded private key for client auth
- `key_file` (String) Path to a file containing the PEM encoded private key for client auth
- `password` (String, Sensitive) Password to use for API authentication to Elasticsearch.
- `username` (String) Username to use for API authentication to Elasticsearch.


<a id="nestedblock--fleet"></a>
### Nested Schema for `fleet`

Optional:

- `api_key` (String, Sensitive) API Key to use for authentication to Fleet.
- `bearer_token` (String, Sensitive) Bearer Token to use for authentication to Fleet.
- `ca_certs` (List of String) A list of paths to CA certificates to validate the certificate presented by the Fleet server.
- `endpoint` (String, Sensitive) The Fleet server where the terraform provider will point to, this must include the http(s) schema and port number.
- `headers` (Map of String, Sensitive) A map of headers to be sent with each request to Fleet. Fleet inherits `kibana.headers` unless an explicit Fleet endpoint (`fleet.endpoint` or `FLEET_ENDPOINT`) is set. When configured, `fleet.headers` replaces the inherited set rather than merging with it, and `{}` sends no custom headers. Credentials are still inherited when an explicit endpoint is set. Kibana API calls made by Fleet resources use `kibana.headers` only. Custom header values may appear in provider debug logs: Authorization is masked, but arbitrary custom proxy-token headers are not generally redacted.
- `insecure` (Boolean) Disable TLS certificate validation
- `password` (String, Sensitive) Password to use for API authentication to Fleet.
- `username` (String) Username to use for API authentication to Fleet.


<a id="nestedblock--kibana"></a>
### Nested Schema for `kibana`

Optional:

- `api_key` (String, Sensitive) API Key to use for authentication to Kibana
- `bearer_token` (String, Sensitive) Bearer Token to use for authentication to Kibana
- `ca_certs` (List of String) A list of paths to CA certificates to validate the certificate presented by the Kibana server.
- `endpoints` (List of String, Sensitive) A comma-separated list of endpoints where the terraform provider will point to, this must include the http(s) schema and port number.
- `headers` (Map of String, Sensitive) A map of headers to be sent with each request to Kibana. Custom header values may appear in provider debug logs: Authorization is masked, but arbitrary custom proxy-token headers are not generally redacted.
- `insecure` (Boolean) Disable TLS certificate validation
- `password` (String, Sensitive) Password to use for API authentication to Kibana.
- `username` (String) Username to use for API authentication to Kibana.
