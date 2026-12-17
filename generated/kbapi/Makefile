.DEFAULT_GOAL = help
SHELL := /bin/bash
ROOT_DIR := $(shell dirname $(realpath $(firstword $(MAKEFILE_LIST))))

github_ref ?= cca2b0fef5ff788f5c69343020619c82683163a1
oas_url    := https://raw.githubusercontent.com/elastic/kibana/$(github_ref)/oas_docs/output/kibana.yaml

.PHONY: all
all: clean download transform generate ## Fetch, bundle, transform, and generate the API


.PHONY: download
download: oas.yaml ## Download the remote schema

oas.yaml:
	curl -sSfo oas.yaml "$(oas_url)"

.PHONY: transform
transform: download ## Transform and filter the schema
	go run $(ROOT_DIR)/transform_schema.go -i ./oas.yaml -o ./oas-filtered.yaml

.PHONY: generate
generate: ## Generate the API
	go tool github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen -config oapi-config.yaml ./oas-filtered.yaml


.PHONY: test
test: ## Run the schema transform unit tests
	go test $(ROOT_DIR)/transform_schema.go $(ROOT_DIR)/transform_schema_test.go

.PHONY: clean
clean: ## Remove any downloaded files
	rm -rf oas.yaml oas-filtered.yaml


.PHONY: help
help: ## Show this help
	@ awk 'BEGIN {FS = ":.*##"; printf "Usage: make \033[36m<target>\033[0m\n\nTargets:\n"} /^[a-zA-Z_-]+:.*?##/ { printf "  \033[36m%-10s\033[0m\t%s\n", $$1, $$2 }' $(MAKEFILE_LIST) | column -s$$'\t' -t
