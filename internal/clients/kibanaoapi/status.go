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

package kibanaoapi

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/elastic/terraform-provider-elasticstack/generated/kbapi"
	"github.com/elastic/terraform-provider-elasticstack/internal/diagutil"
	fwdiag "github.com/hashicorp/terraform-plugin-framework/diag"
)

// kibanaStatusDTO is a minimal DTO for parsing the Kibana status response body.
type kibanaStatusDTO struct {
	Version struct {
		Number      string  `json:"number"`
		BuildFlavor *string `json:"build_flavor"`
	} `json:"version"`
}

// GetKibanaStatus calls the Kibana status API and returns the parsed version
// number and build flavor. BuildFlavor is an empty string when absent (i.e. on
// older stateful deployments that predate the serverless distinction).
func GetKibanaStatus(ctx context.Context, client *kbapi.ClientWithResponses) (versionNumber string, buildFlavor string, diags fwdiag.Diagnostics) {
	resp, err := client.GetStatusWithResponse(ctx, &kbapi.GetStatusParams{})
	if err != nil {
		return "", "", fwdiag.Diagnostics{
			fwdiag.NewErrorDiagnostic("Failed to get Kibana status", err.Error()),
		}
	}

	if diags := diagutil.HandleStatusResponse(resp.StatusCode(), resp.Body, http.StatusOK); diags.HasError() {
		return "", "", diags
	}

	var dto kibanaStatusDTO
	if err := json.Unmarshal(resp.Body, &dto); err != nil {
		return "", "", fwdiag.Diagnostics{
			fwdiag.NewErrorDiagnostic("Failed to parse Kibana status response", err.Error()),
		}
	}

	if dto.Version.Number == "" {
		return "", "", fwdiag.Diagnostics{
			fwdiag.NewErrorDiagnostic(
				"Failed to get version from Kibana status",
				"The 'version.number' field was absent or empty in the Kibana status response. "+
					"Kibana 9.5.0 and later omit it when the user lacks the Elasticsearch 'monitor' cluster privilege. "+
					"Grant that privilege to the user or API key configured for Kibana.",
			),
		}
	}

	flavor := ""
	if dto.Version.BuildFlavor != nil {
		flavor = *dto.Version.BuildFlavor
	}

	return dto.Version.Number, flavor, nil
}
