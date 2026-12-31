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

	"github.com/elastic/terraform-provider-elasticstack/internal/utils/typeutils"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// destinationsUniqueValidator rejects a destinations list in which two
// elements share both type and id. Unknown elements and values are skipped
// until they resolve.
func destinationsUniqueValidator() validator.List {
	return destinationsUnique{}
}

type destinationsUnique struct{}

func (destinationsUnique) Description(_ context.Context) string {
	return "each destination type and id pair must be unique"
}

func (v destinationsUnique) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (destinationsUnique) ValidateList(_ context.Context, req validator.ListRequest, resp *validator.ListResponse) {
	if !typeutils.IsKnown(req.ConfigValue) {
		return
	}
	type key struct{ destinationType, id string }
	seen := make(map[key]struct{}, len(req.ConfigValue.Elements()))
	for index, element := range req.ConfigValue.Elements() {
		destination, ok := element.(types.Object)
		if !ok || !typeutils.IsKnown(destination) {
			continue
		}
		destinationType, typeOK := destination.Attributes()["type"].(types.String)
		id, idOK := destination.Attributes()["id"].(types.String)
		if !typeOK || !idOK || !typeutils.IsKnown(destinationType) || !typeutils.IsKnown(id) {
			continue
		}
		k := key{destinationType.ValueString(), id.ValueString()}
		if _, duplicate := seen[k]; duplicate {
			resp.Diagnostics.AddAttributeError(
				req.Path.AtListIndex(index),
				"Duplicate destination",
				`Destination type "`+k.destinationType+`" with id "`+k.id+`" is listed more than once. Each destination can appear at most once.`,
			)
			continue
		}
		seen[k] = struct{}{}
	}
}
