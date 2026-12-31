provider "elasticstack" {
  elasticsearch {}
  kibana {}
}

resource "elasticstack_kibana_alerting_v2_rule" "test" {
  kind = "alert"

  metadata = {
    # 128 emoji = 256 UTF-16 code units = 512 bytes. Exactly on Kibana's limit,
    # but it would be rejected by a byte-counting length validator.
    name = join("", [for i in range(128) : "😀"])
  }

  schedule = {
    every = "1m"
  }

  query = {
    base = "FROM logs-* | STATS count = COUNT(*) BY host.name"
  }

  recovery = {
    strategy = "no_breach"
  }

  no_data = {
    strategy = "ignore"
  }
}
