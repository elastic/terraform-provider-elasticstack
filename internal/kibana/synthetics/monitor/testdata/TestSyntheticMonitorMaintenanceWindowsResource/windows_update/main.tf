variable "name" {
  type = string
}

provider "elasticstack" {
  elasticsearch {}
  kibana {}
  fleet {}
}

resource "elasticstack_fleet_agent_download_source" "default" {
  name      = "Agent Download Source Monitor Windows ${var.name}"
  source_id = "agent-download-source-monitor-windows-${var.name}"
  default   = false
  host      = "https://artifacts.elastic.co/downloads/elastic-agent"
  space_ids = ["default"]
}

resource "elasticstack_fleet_agent_policy" "apl-http-monitor-windows" {
  name               = "TestMonitorResource Agent Policy - ${var.name}"
  namespace          = "testacc"
  description        = "TestMonitorResource Agent Policy"
  monitor_logs       = true
  monitor_metrics    = true
  skip_destroy       = false
  download_source_id = elasticstack_fleet_agent_download_source.default.source_id
}

resource "elasticstack_kibana_synthetics_private_location" "pl-http-monitor-windows" {
  label           = "monitor-pll-${var.name}"
  agent_policy_id = elasticstack_fleet_agent_policy.apl-http-monitor-windows.policy_id
}

resource "elasticstack_kibana_maintenance_window" "nightly" {
  title = "nightly - ${var.name}"

  custom_schedule = {
    start    = "2026-01-01T02:00:00.000Z"
    duration = "1h"
    recurring = {
      every = "1d"
    }
  }
}

resource "elasticstack_kibana_maintenance_window" "weekly" {
  title = "weekly - ${var.name}"

  custom_schedule = {
    start    = "2026-01-01T04:00:00.000Z"
    duration = "1h"
    recurring = {
      every = "1w"
    }
  }
}

resource "elasticstack_kibana_synthetics_monitor" "http" {
  name              = "TestHttpMonitorWindows - ${var.name}"
  private_locations = [elasticstack_kibana_synthetics_private_location.pl-http-monitor-windows.label]
  maintenance_windows = [
    elasticstack_kibana_maintenance_window.nightly.id,
    elasticstack_kibana_maintenance_window.weekly.id,
  ]
  http = {
    url = "http://localhost:5601"
  }
}
