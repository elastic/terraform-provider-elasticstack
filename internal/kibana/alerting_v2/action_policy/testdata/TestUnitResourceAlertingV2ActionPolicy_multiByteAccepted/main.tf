provider "elasticstack" {
  elasticsearch {}
  kibana {}
}

resource "elasticstack_kibana_alerting_v2_action_policy" "test" {
  # Valid by character count, but each would be rejected by a byte-counting
  # length validator: 200 CJK characters are 600 bytes, and the tag and
  # destination id are 100 characters (300 bytes) each.
  name        = join("", [for i in range(200) : "语"])
  description = join("", [for i in range(1000) : "语"])

  destinations = [
    {
      type = "workflow"
      id   = join("", [for i in range(100) : "语"])
    },
  ]

  matcher = {
    tags       = [join("", [for i in range(100) : "语"])]
    expression = join("", [for i in range(1000) : "语"])
  }
}
