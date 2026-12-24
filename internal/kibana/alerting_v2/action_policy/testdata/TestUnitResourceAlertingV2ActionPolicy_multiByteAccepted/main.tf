provider "elasticstack" {
  elasticsearch {}
  kibana {}
}

resource "elasticstack_kibana_alerting_v2_action_policy" "test" {
  # Valid by UTF-16 code unit count, which is how Kibana counts, but each
  # would be rejected by a byte-counting length validator: 1000 CJK characters
  # are 3000 bytes, and the tag and destination id are 100 characters (300
  # bytes) each. The name sits exactly on the limit: 128 emoji are 256 UTF-16
  # code units.
  name        = join("", [for i in range(128) : "😀"])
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
