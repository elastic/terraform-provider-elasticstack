provider "elasticstack" {
  elasticsearch {}
  kibana {}
}

resource "elasticstack_kibana_space" "test_space" {
  space_id = var.space_id
  name     = "Issue 4282 Test Space"
}

resource "elasticstack_kibana_security_role" "test_role" {
  name = var.role_name
  # Kibana 9.5+ omits its version from /api/status without the monitor privilege.
  elasticsearch {
    cluster = ["monitor"]
  }

  kibana {
    base = []
    feature {
      name       = "fleet"
      privileges = ["all"]
    }
    feature {
      name       = "fleetv2"
      privileges = ["all"]
    }
    spaces = [elasticstack_kibana_space.test_space.space_id]
  }
}

resource "elasticstack_elasticsearch_security_user" "test_user" {
  username = var.username
  password = var.password
  roles    = [elasticstack_kibana_security_role.test_role.name]
}
