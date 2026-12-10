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

package output

import (
	"context"

	"github.com/elastic/terraform-provider-elasticstack/internal/entitycore"
	"github.com/hashicorp/go-version"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
)

var (
	MinVersionOutputKafka               = version.Must(version.NewVersion("8.13.0"))
	MinVersionOutputSSLVerificationMode = version.Must(version.NewVersion("8.10.0"))
	MinVersionOutputPreset              = version.Must(version.NewVersion("8.12.0"))

	// MinVersionOutputSecrets is the first version whose Fleet API accepts
	// kafka password, Kafka/Logstash ssl.key and remote_elasticsearch
	// service_token under the request `secrets` object and clears the plain
	// field when the value moves there.
	MinVersionOutputSecrets = version.Must(version.NewVersion("8.13.0"))
	// MinVersionOutputSecretsSSLKeyAllTypes is the first version whose Fleet
	// API accepts `secrets.ssl.key` on elasticsearch and remote_elasticsearch
	// outputs as well.
	MinVersionOutputSecretsSSLKeyAllTypes = version.Must(version.NewVersion("9.1.0"))
	// MinVersionOutputStoredValueRemovalClears is the first version whose
	// Fleet API clears an output's reference to a stored value that an update
	// removes (elastic/kibana#299235, also in 9.6.0). Earlier versions delete
	// the value and keep the reference.
	MinVersionOutputStoredValueRemovalClears = version.Must(version.NewVersion("9.5.7"))
)

var (
	_ resource.Resource                 = newOutputResource()
	_ resource.ResourceWithConfigure    = newOutputResource()
	_ resource.ResourceWithImportState  = newOutputResource()
	_ resource.ResourceWithUpgradeState = newOutputResource()
)

type outputResource struct {
	*entitycore.KibanaResource[outputModel]
	*entitycore.SpaceImporter
}

func newOutputResource() *outputResource {
	return &outputResource{
		KibanaResource: entitycore.NewKibanaResource[outputModel](
			entitycore.ComponentFleet,
			"output",
			entitycore.KibanaResourceOptions[outputModel]{
				Schema: getSchema,
				Read:   readOutput,
				Delete: deleteOutput,
				Create: createOutput,
				Update: updateOutput,
			},
		),
		SpaceImporter: entitycore.NewSpaceImporter(path.Root("output_id")),
	}
}

// NewResource is a helper function to simplify the provider implementation.
func NewResource() resource.Resource {
	return newOutputResource()
}

func (r *outputResource) UpgradeState(context.Context) map[int64]resource.StateUpgrader {
	return map[int64]resource.StateUpgrader{
		0: {
			// Legacy provider versions used a block for the `ssl` attribute which means it was stored as a list.
			// This upgrader migrates the list into a single object if available within the raw state
			StateUpgrader: upgradeStateV0,
		},
	}
}
