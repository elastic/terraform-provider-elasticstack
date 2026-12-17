variable "inference_id" {
  description = "The inference endpoint ID"
  type        = string
}

variable "api_key" {
  description = "The API key used by the inference service"
  type        = string
  sensitive   = true
}

variable "user" {
  description = "The task_settings user"
  type        = string
}

variable "update_timeout" {
  description = "The update timeout"
  type        = string
  default     = null
}

provider "elasticstack" {
  elasticsearch {}
}

# The url points at a closed local port, so the validation call that
# Elasticsearch makes for every accepted update fails without a real API key.
resource "elasticstack_elasticsearch_inference_endpoint" "test" {
  inference_id = var.inference_id
  task_type    = "completion"
  service      = "openai"
  service_settings = jsonencode({
    api_key  = var.api_key
    model_id = "gpt-4o"
    url      = "http://127.0.0.1:1/v1/chat/completions"
  })
  task_settings = jsonencode({
    user = var.user
  })
  timeouts = {
    update = var.update_timeout
  }
}
