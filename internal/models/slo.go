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

package models

import (
	"github.com/elastic/terraform-provider-elasticstack/generated/kbapi"
)

// SloSettings holds the SLO settings that the provider manages. Fields are
// pointers so that unset values are omitted from API requests.
type SloSettings struct {
	SyncDelay              *string `json:"syncDelay,omitempty"`
	Frequency              *string `json:"frequency,omitempty"`
	SyncField              *string `json:"syncField,omitempty"`
	PreventInitialBackfill *bool   `json:"preventInitialBackfill,omitempty"`
}

type Slo struct {
	SloID           string
	Name            string
	Description     string
	Indicator       kbapi.KibanaHTTPAPIsSLOIndicator
	TimeWindow      kbapi.KibanaHTTPAPIsSLOTimeWindow
	BudgetingMethod kbapi.KibanaHTTPAPIsSLOBudgetingMethod
	Objective       kbapi.KibanaHTTPAPIsSLOObjective
	Settings        *SloSettings
	SpaceID         string
	GroupBy         []string
	Tags            []string
	Enabled         bool
	Artifacts       *kbapi.KibanaHTTPAPIsSLOArtifacts
}
