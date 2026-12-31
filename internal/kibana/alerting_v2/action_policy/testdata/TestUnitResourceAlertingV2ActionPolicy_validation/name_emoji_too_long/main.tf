provider "elasticstack" {
  elasticsearch {}
  kibana {}
}

resource "elasticstack_kibana_alerting_v2_action_policy" "test" {
  # 129 emoji are 129 code points but 258 UTF-16 code units, which is how
  # Kibana counts the 256 limit.
  name = join("", [for i in range(129) : "😀"])

  destinations = [
    {
      type = "workflow"
      id   = "wf-1"
    },
  ]
}
