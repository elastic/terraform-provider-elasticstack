variable "inference_id" {
  description = "The inference endpoint ID"
  type        = string
}

variable "api_key" {
  description = "The API key used by the inference service"
  type        = string
  sensitive   = true
}

provider "elasticstack" {
  elasticsearch {}
}

# The output is not known during planning whenever the input changes.
resource "terraform_data" "api_key" {
  input = var.api_key
}

resource "elasticstack_elasticsearch_inference_endpoint" "test" {
  inference_id = var.inference_id
  task_type    = "completion"
  service      = "openai"
  service_settings = jsonencode({
    api_key  = terraform_data.api_key.output
    model_id = "gpt-4o"
  })
}
