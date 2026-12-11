// Licensed to Elasticsearch B.V. under one or more contributor
// license agreements. See the NOTICE file distributed with
// this work for additional information regarding copyright
// ownership. Elasticsearch B.V. licenses this file to you under
// the Apache License, Version 2.0 (the "License"); you may
// not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing,
// software distributed under the License is distributed on an
// "AS IS" BASIS, WITHOUT WARRANTIES OR CONDITIONS OF ANY
// KIND, either express or implied.  See the License for the
// specific language governing permissions and limitations
// under the License.

package inferenceendpoint

import (
	"context"
	"fmt"
	"strings"

	"github.com/elastic/terraform-provider-elasticstack/internal/utils/customtypes"
	"github.com/hashicorp/go-version"
	"github.com/hashicorp/terraform-plugin-framework-jsontypes/jsontypes"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

const inferenceEndpointDescription = "Creates or updates an inference endpoint." +
	"See the [inference endpoint API documentation](https://www.elastic.co/docs/api/doc/elasticsearch/operation/operation-inference-put-1) for more details. " +
	"The provider reads the Elasticsearch version when it creates or updates an endpoint, which needs the `monitor` cluster privilege."

var (
	MinSupportedVersion = version.Must(version.NewVersion("8.18.0"))
	// MinVersionPartialServiceSettingsUpdate is the first Elasticsearch version
	// whose Inference Update API rejects service settings it cannot update in
	// place and accepts service_settings without the service's secret. Earlier
	// versions require the secret whenever service_settings is sent and ignore
	// the settings they cannot update.
	MinVersionPartialServiceSettingsUpdate = version.Must(version.NewVersion("9.5.0"))
	validTaskTypes                         = []string{"sparse_embedding", "text_embedding", "rerank", "completion", "chat_completion", "embedding"}
	taskTypesMarkdown                      = fmt.Sprintf("[`%s`]", strings.Join(validTaskTypes, "`, `"))
)

// getSchemaFactory returns the schema for the inference endpoint resource without
// the elasticsearch_connection block; the envelope injects that block automatically.
func getSchemaFactory(_ context.Context) schema.Schema {
	return schema.Schema{
		MarkdownDescription: inferenceEndpointDescription,
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "Internal identifier of the resource.",
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"inference_id": schema.StringAttribute{
				MarkdownDescription: "The unique identifier of the inference endpoint.",
				Required:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"task_type": schema.StringAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: fmt.Sprintf("must be one of %s", taskTypesMarkdown),

				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplaceIfConfigured(),
					stringplanmodifier.UseStateForUnknown(),
				},
				Validators: []validator.String{
					stringvalidator.OneOf(validTaskTypes...),
				},
			},
			"service": schema.StringAttribute{
				MarkdownDescription: "The service type for the inference endpoint (e.g. `openai`, `cohere`, `elasticsearch`).",
				Required:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"service_settings": schema.StringAttribute{
				MarkdownDescription: "Settings specific to the service provider, as a JSON object. May include credentials and model identifiers. " +
					"Which of these settings Elasticsearch updates in place depends on the service and the Elasticsearch version; credentials are among them. " +
					"Adding or changing a setting that cannot be updated in place, for example `model_id`, is rejected by Elasticsearch 9.5.0 and later " +
					"with an error that names the setting, and ignored by earlier versions; replace the resource to apply it. " +
					"Removing a key from this object is different: it does not remove the setting from the endpoint, because Elasticsearch merges an update into the stored settings. " +
					"The apply succeeds with a warning and the endpoint keeps the setting; replace the resource to remove it.",
				Required:   true,
				CustomType: jsontypes.NormalizedType{},
				Sensitive:  true,
			},
			"task_settings": schema.StringAttribute{
				MarkdownDescription: "Task-specific settings, as a JSON object. Optional and service-dependent. " +
					"Only keys explicitly set here are tracked; server-applied defaults returned by the API are ignored to avoid perpetual drift. " +
					"Removing a key or the attribute does not remove the setting from the endpoint, because Elasticsearch merges an update into the stored settings. " +
					"The apply succeeds with a warning; replace the resource to remove it.",
				Optional:   true,
				CustomType: jsontypes.NormalizedType{},
			},
			"chunking_settings": schema.StringAttribute{
				MarkdownDescription: "Configuration for chunking input text, as a JSON object. Applicable only for embedding task types. " +
					"Removing the attribute leaves the chunking settings of the endpoint as they are, and the apply warns about it; replace the resource to reset them.",
				Optional:   true,
				CustomType: customtypes.NewJSONWithDefaultsType(populateChunkingSettingsDefaults),
			},
		},
	}
}
