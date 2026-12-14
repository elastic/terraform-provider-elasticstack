variable "watch_id" {
  type = string
}

provider "elasticstack" {
  elasticsearch {}
}

resource "elasticstack_elasticsearch_watch" "test" {
  watch_id = var.watch_id
  active   = false

  trigger = jsonencode({ schedule = { cron = "0 0/1 * * * ?" } })

  input = jsonencode({
    http = {
      request = {
        scheme  = "http"
        host    = "127.0.0.1"
        port    = 9
        method  = "post"
        path    = "/"
        params  = {}
        headers = {}
        body    = { source = { key = "{{ctx.metadata.name}}" } }
      }
    }
  })

  actions = jsonencode({
    acc_webhook = {
      foreach        = "ctx.payload.items"
      max_iterations = 5
      webhook = {
        scheme = "http"
        host   = "127.0.0.1"
        port   = 9
        method = "post"
        path   = "/"
        params = {}
        body   = { source = { key = "{{ctx.payload.name}}" } }
        headers = {
          "Content-Type" = "application/json"
          Authorization  = "Bearer acc-body-secret-1b2c"
        }
      }
    }
    # An action id that happens to be "simple" is not a simple input.
    simple = {
      webhook = {
        scheme  = "http"
        host    = "127.0.0.1"
        port    = 9
        method  = "post"
        path    = "/"
        params  = {}
        headers = {}
        body    = { source = { key = "{{ctx.payload.name}}" } }
      }
    }
    # A string source gets lang injected but no options.
    str_source = {
      webhook = {
        scheme  = "http"
        host    = "127.0.0.1"
        port    = 9
        method  = "post"
        path    = "/"
        params  = {}
        headers = {}
        body    = { source = "{\"key\":\"{{ctx.payload.name}}\"}" }
      }
    }
  })
}
