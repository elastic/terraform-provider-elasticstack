variable "username" {
  description = "The username for the security user"
  type        = string
}

variable "password" {
  description = "The password for the security user"
  type        = string
  sensitive   = true
}

provider "elasticstack" {
  elasticsearch {}
}

resource "elasticstack_elasticsearch_security_user" "test" {
  username  = var.username
  password  = var.password
  roles     = ["viewer"]
  full_name = "Other User"
}
