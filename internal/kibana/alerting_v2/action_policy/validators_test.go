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

package actionpolicy

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/require"
)

var destinationAttrTypes = map[string]attr.Type{"type": types.StringType, "id": types.StringType}

func destination(destinationType, id attr.Value) attr.Value {
	return types.ObjectValueMust(destinationAttrTypes, map[string]attr.Value{"type": destinationType, "id": id})
}

func validateDestinations(elements ...attr.Value) validator.ListResponse {
	resp := validator.ListResponse{}
	destinationsUniqueValidator().ValidateList(context.Background(), validator.ListRequest{
		Path:        path.Root("destinations"),
		ConfigValue: types.ListValueMust(types.ObjectType{AttrTypes: destinationAttrTypes}, elements),
	}, &resp)
	return resp
}

func TestDestinationsUniqueValidator(t *testing.T) {
	t.Parallel()

	wf := types.StringValue("workflow")

	t.Run("distinct ids pass", func(t *testing.T) {
		t.Parallel()
		resp := validateDestinations(destination(wf, types.StringValue("a")), destination(wf, types.StringValue("b")))
		require.False(t, resp.Diagnostics.HasError(), "unexpected diagnostics: %v", resp.Diagnostics)
	})

	t.Run("duplicate pair is rejected at the second element", func(t *testing.T) {
		t.Parallel()
		resp := validateDestinations(destination(wf, types.StringValue("a")), destination(wf, types.StringValue("a")))
		require.True(t, resp.Diagnostics.HasError())
		require.Contains(t, resp.Diagnostics[0].Detail(), `"a" is listed more than once`)
	})

	t.Run("unknown ids are skipped", func(t *testing.T) {
		t.Parallel()
		resp := validateDestinations(destination(wf, types.StringUnknown()), destination(wf, types.StringUnknown()))
		require.False(t, resp.Diagnostics.HasError())
	})
}
