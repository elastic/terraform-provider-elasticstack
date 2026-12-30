variable "index_name" {
  type = string
}

provider "elasticstack" {
  elasticsearch {}
  kibana {}
}

resource "elasticstack_elasticsearch_index" "idx" {
  name                = var.index_name
  deletion_protection = false
}

# Mirrors a module that always passes both maps, empty when nothing is configured.
resource "elasticstack_kibana_data_view" "fa_dv" {
  data_view = {
    title             = "${var.index_name}*"
    name              = "${var.index_name}-renamed"
    time_field_name   = "@timestamp"
    runtime_field_map = {}
    field_attrs       = {}
  }
  depends_on = [elasticstack_elasticsearch_index.idx]
}
