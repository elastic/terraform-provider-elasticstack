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

package integration

import (
	"github.com/elastic/terraform-provider-elasticstack/internal/entitycore"
	"github.com/hashicorp/go-version"
	"github.com/hashicorp/terraform-plugin-framework/resource"
)

var (
	_ resource.Resource                 = newIntegrationResource()
	_ resource.ResourceWithUpgradeState = newIntegrationResource()

	// MinVersionIgnoreMappingUpdateErrors is the minimum version that supports the ignore_mapping_update_errors parameter
	MinVersionIgnoreMappingUpdateErrors = version.Must(version.NewVersion("8.11.0"))
	// MinVersionSkipDataStreamRollover is the minimum version that supports the skip_data_stream_rollover parameter
	MinVersionSkipDataStreamRollover = MinVersionIgnoreMappingUpdateErrors
	// MinVersionAllowOutdatedVersion is the minimum version that supports the allow_outdated_version parameter
	MinVersionAllowOutdatedVersion = version.Must(version.NewVersion("9.6.0"))
	// MinVersionAcknowledgeBreakingChanges is the minimum version that supports the acknowledge_breaking_changes parameter
	MinVersionAcknowledgeBreakingChanges = version.Must(version.NewVersion("9.5.7"))
	// MinVersionSpaceAwareIntegration is the minimum version that supports space-aware kibana_assets endpoints
	MinVersionSpaceAwareIntegration = version.Must(version.NewVersion("9.1.0"))
)

type integrationResource struct {
	*entitycore.KibanaResource[integrationModel]
}

func newIntegrationResource() *integrationResource {
	return &integrationResource{
		KibanaResource: entitycore.NewKibanaResource[integrationModel](
			entitycore.ComponentFleet,
			"integration",
			entitycore.KibanaResourceOptions[integrationModel]{
				Schema: integrationSchema,
				Read:   readIntegration,
				Delete: deleteIntegration,
				Create: createIntegration,
				Update: updateIntegration,
			},
		),
	}
}

// NewResource is a helper function to simplify the provider implementation.
func NewResource() resource.Resource {
	return newIntegrationResource()
}
