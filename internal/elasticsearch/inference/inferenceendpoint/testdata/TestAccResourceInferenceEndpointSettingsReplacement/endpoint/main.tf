variable "inference_id" {
  description = "The inference endpoint ID"
  type        = string
}

variable "service_settings" {
  description = "The service_settings JSON"
  type        = string
  sensitive   = true
}

variable "task_settings" {
  description = "The task_settings JSON"
  type        = string
}

provider "elasticstack" {
  elasticsearch {}
}

resource "elasticstack_elasticsearch_inference_endpoint" "test" {
  inference_id     = var.inference_id
  task_type        = "completion"
  service          = "openai"
  service_settings = var.service_settings
  task_settings    = var.task_settings
}
