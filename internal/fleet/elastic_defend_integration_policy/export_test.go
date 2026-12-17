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

// export_test.go exposes internal functions for white-box unit tests in the
// _test package. This file is only compiled during testing.

package elasticdefendintegrationpolicy

// ElasticDefendIntegrationPolicyModel is the exported alias for testing.
type ElasticDefendIntegrationPolicyModel = elasticDefendIntegrationPolicyModel

// DefendPrivateState is the exported alias for testing.
type DefendPrivateState = defendPrivateState

// PopulateModelFromAPI is exported for unit tests.
var PopulateModelFromAPI = populateModelFromAPI

// BuildBootstrapRequest is exported for unit tests.
var BuildBootstrapRequest = buildBootstrapRequest

// BuildFinalizeRequest is exported for unit tests.
var BuildFinalizeRequest = buildFinalizeRequest

// AdvancedSettingsMapFromTerraform is exported for unit tests.
var AdvancedSettingsMapFromTerraform = advancedSettingsMapFromTerraform

// AdvancedSettingsFromPolicyData is exported for unit tests.
var AdvancedSettingsFromPolicyData = advancedSettingsFromPolicyData

// MergeAdvancedSettingsIntoPolicy is exported for unit tests.
var MergeAdvancedSettingsIntoPolicy = mergeAdvancedSettingsIntoPolicy

// BuildPolicyPayload is exported for unit tests.
var BuildPolicyPayload = buildPolicyPayload

// AdvancedSettingsMapToTerraform is exported for unit tests.
var AdvancedSettingsMapToTerraform = advancedSettingsMapToTerraform

// ExtractPrivateStateFromResponse is exported for unit tests.
var ExtractPrivateStateFromResponse = extractPrivateStateFromResponse

// FillMissingOSBlocks is exported for unit tests.
var FillMissingOSBlocks = fillMissingOSBlocks

// CarryStoredAdvancedSettings is exported for unit tests.
var CarryStoredAdvancedSettings = carryStoredAdvancedSettings

// MapPolicyFromAPI is exported for unit tests.
var MapPolicyFromAPI = mapPolicyFromAPI

// FetchStoredPolicyData is exported for unit tests.
var FetchStoredPolicyData = fetchStoredPolicyData

// ExtractPolicyDataFromResponse is exported for unit tests.
var ExtractPolicyDataFromResponse = extractPolicyDataFromResponse
