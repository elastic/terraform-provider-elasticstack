variable "dashboard_title" {
  type = string
}

resource "elasticstack_kibana_dashboard" "test" {
  title       = var.dashboard_title
  description = "Dashboard with XY Chart Panel"
  time_range = {
    from = "now-15m"
    to   = "now"
  }
  refresh_interval = {
    pause = true
    value = 0
  }
  query = {
    language   = "kql"
    expression = ""
  }
  panels = [{
    type = "vis"
    grid = {
      x = 0
      y = 0
      w = 24
      h = 15
    }
    vis_config = {
      by_value = {
        xy_chart_config = {
          title       = "Sample XY Chart"
          description = "Test XY chart visualization"
          axis = {
            y = {
              scale = "linear"
              domain_json = jsonencode({
                type = "fit"
              })
              title = {
                value   = "Count"
                visible = true
              }
            }
            x = {
              title = {
                value   = "Timestamp"
                visible = true
              }
            }
          }
          decorations = {
            fill_opacity = 0.3
          }
          fitting = {
            type = "none"
          }
          layers = [
            {
              type = "line"
              data_layer = {
                ignore_global_filters = false
                sampling              = 1
                data_source_json = jsonencode({
                  type          = "data_view_spec"
                  index_pattern = "metrics-*"
                  time_field    = "@timestamp"
                })
                x_json = jsonencode({
                  operation               = "date_histogram"
                  field                   = "@timestamp"
                  suggested_interval      = "auto"
                  use_original_time_range = true
                  include_empty_rows      = true
                  drop_partial_intervals  = false
                })
                breakdown_by_json = jsonencode({
                  operation   = "terms"
                  fields      = ["host.name"]
                  collapse_by = "avg"
                  color = {
                    mode    = "categorical"
                    palette = "kibana_palette"
                    mapping = []
                  }
                })
                y = [
                  {
                    config_json = jsonencode({
                      operation = "count"
                      field     = "host.name"
                    })
                  }
                ]
              }
            }
          ]
          legend = {
            visibility = "visible"
            inside     = false
            position   = "right"
          }
        }
      }
    }
  }]
}
