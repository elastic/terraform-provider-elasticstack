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
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/elastic/terraform-provider-elasticstack/generated/kbapi"
	"github.com/elastic/terraform-provider-elasticstack/internal/clients"
	"github.com/elastic/terraform-provider-elasticstack/internal/utils/typeutils"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
)

// Fleet keeps an output's kafka password, ssl.key and service_token in its
// secret store once every Fleet Server supports it. Before Kibana 9.5.7 /
// 9.6.0 (elastic/kibana#299235), Kibana only manages a stored value through the
// request's `secrets` object: a plain field sent on update deletes the stored
// secret but leaves the output, and every agent policy using it, referencing
// the deleted id. Fleet Server then cannot resolve it and agents lose the
// credential. The resource therefore sends these values under `secrets`
// whenever the stack accepts them there. When secret storage is disabled,
// Kibana copies a `secrets` value back into the plain field, so the same
// request works in both modes.
//
// Removing a stored value cannot be expressed safely on those versions: the
// saved-object update merges nested objects and the request schema rejects
// null, so the deleted value's reference stays whatever the request carries.
// The resource refuses an update that would remove one.

// outputSecretsSupport records which output fields the connected stack
// accepts under the request `secrets` object. The zero value sends every
// field in its plain request field.
type outputSecretsSupport struct {
	// base covers kafka password, Kafka and Logstash ssl.key, and
	// remote_elasticsearch service_token.
	base bool
	// sslKeyAllTypes extends ssl.key to elasticsearch and
	// remote_elasticsearch outputs.
	sslKeyAllTypes bool
	// removalClears reports that Fleet clears an output's reference to a
	// stored value that an update removes.
	removalClears bool
}

func resolveOutputSecretsSupport(ctx context.Context, client *clients.KibanaScopedClient) (outputSecretsSupport, diag.Diagnostics) {
	var diags diag.Diagnostics
	var s outputSecretsSupport

	var d diag.Diagnostics
	s.base, d = client.EnforceMinVersion(ctx, MinVersionOutputSecrets)
	diags.Append(d...)
	s.sslKeyAllTypes, d = client.EnforceMinVersion(ctx, MinVersionOutputSecretsSSLKeyAllTypes)
	diags.Append(d...)
	s.removalClears, d = client.EnforceMinVersion(ctx, MinVersionOutputStoredValueRemovalClears)
	diags.Append(d...)

	return s, diags
}

// sslKey reports whether ssl.key is sent under `secrets` for outputType.
func (s outputSecretsSupport) sslKey(outputType string) bool {
	switch outputType {
	case outputTypeKafka, outputTypeLogstash:
		return s.base
	case outputTypeElasticsearch, outputTypeRemoteElasticsearch:
		return s.sslKeyAllTypes
	default:
		return false
	}
}

// outputSecretsPayload is the request `secrets` object. Values are always
// sent as literals: Fleet stores each one and replaces (and deletes) the
// previously stored value.
type outputSecretsPayload struct {
	Password     *string                  `json:"password,omitempty"`
	ServiceToken *string                  `json:"service_token,omitempty"`
	Ssl          *outputSSLSecretsPayload `json:"ssl,omitempty"`
}

type outputSSLSecretsPayload struct {
	Key *string `json:"key,omitempty"`
}

func (p outputSecretsPayload) isEmpty() bool {
	return p.Password == nil && p.ServiceToken == nil && p.Ssl == nil
}

// moveSSLKeyToSecrets moves the plain ssl.key of ssl into payload when
// enabled. The returned ssl object then never carries the key; it is an
// empty object rather than nil when the key was its only field, so that Fleet
// overwrites a previously saved plain ssl object instead of keeping it.
func moveSSLKeyToSecrets(ssl *kbapi.KibanaHTTPAPIsOutputSsl, enabled bool, payload *outputSecretsPayload) *kbapi.KibanaHTTPAPIsOutputSsl {
	if !enabled || ssl == nil || ssl.Key == nil {
		return ssl
	}
	payload.Ssl = &outputSSLSecretsPayload{Key: ssl.Key}
	withoutKey := *ssl
	withoutKey.Key = nil
	return &withoutKey
}

// moveToSecrets stores value in *dst and returns nil when enabled; otherwise
// it returns value unchanged for the plain request field.
func moveToSecrets(value *string, enabled bool, dst **string) *string {
	if !enabled || value == nil {
		return value
	}
	*dst = value
	return nil
}

// setOutputSecrets copies payload into a generated request body's anonymous
// `secrets` field. Each output type declares its own anonymous struct and
// union types for the same JSON shape, so the payload is transferred through
// its JSON form. An empty payload leaves the field nil.
func setOutputSecrets[T any](dst **T, payload outputSecretsPayload) error {
	if payload.isEmpty() {
		return nil
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	var out T
	if err := json.Unmarshal(raw, &out); err != nil {
		return err
	}
	*dst = &out
	return nil
}

// configuredStoredValueFields returns the stored-value fields set in model,
// as attribute paths.
func configuredStoredValueFields(ctx context.Context, model outputModel, diags *diag.Diagnostics) []string {
	var fields []string
	if kafka := typeutils.ObjectTypeAs[outputKafkaModel](ctx, model.Kafka, path.Root("kafka"), diags); kafka != nil && typeutils.IsKnown(kafka.Password) && !kafka.Password.IsNull() {
		fields = append(fields, "kafka.password")
	}
	if ssl := typeutils.ObjectTypeAs[outputSslModel](ctx, model.Ssl, path.Root("ssl"), diags); ssl != nil && typeutils.IsKnown(ssl.Key) && !ssl.Key.IsNull() {
		fields = append(fields, "ssl.key")
	}
	if typeutils.IsKnown(model.ServiceToken) && !model.ServiceToken.IsNull() {
		fields = append(fields, "service_token")
	}
	return fields
}

// checkRemovedStoredValues returns an error when current, the output as Fleet
// holds it, references a stored value that plan does not configure. It is only
// needed on stacks that keep the reference after deleting the value. It
// compares with Fleet rather than prior state because an imported output has
// no stored values in state, and because removing a value that Fleet keeps in
// the plain field is safe.
func checkRemovedStoredValues(ctx context.Context, current *kbapi.OutputUnion, plan outputModel) diag.Diagnostics {
	var diags diag.Diagnostics
	if current == nil {
		return diags
	}
	raw, err := current.MarshalJSON()
	if err != nil {
		diags.AddError("Failed to read the output's stored values", err.Error())
		return diags
	}
	var item struct {
		Secrets struct {
			Password     any `json:"password"`
			ServiceToken any `json:"service_token"`
			Ssl          struct {
				Key any `json:"key"`
			} `json:"ssl"`
		} `json:"secrets"`
	}
	if err := json.Unmarshal(raw, &item); err != nil {
		diags.AddError("Failed to read the output's stored values", err.Error())
		return diags
	}

	planned := configuredStoredValueFields(ctx, plan, &diags)
	var removed []string
	for _, f := range []struct {
		name   string
		stored any
	}{
		{"kafka.password", item.Secrets.Password},
		{"ssl.key", item.Secrets.Ssl.Key},
		{"service_token", item.Secrets.ServiceToken},
	} {
		if f.stored != nil && !slices.Contains(planned, f.name) {
			removed = append(removed, f.name)
		}
	}
	if len(removed) == 0 || diags.HasError() {
		return diags
	}
	diags.AddError(
		"Cannot remove a value stored by Fleet on this Kibana version",
		fmt.Sprintf("Fleet keeps %[1]s of this output in its secret store, and the configuration does not set it. "+
			"Kibana versions before %[2]s delete the stored value but keep the output's reference to it, and agents using the output "+
			"then fail. The output was not changed. Set %[1]s in the configuration, or upgrade Kibana to %[2]s or later before removing it. "+
			"To change the output type without upgrading, create a separate output.",
			strings.Join(removed, ", "), MinVersionOutputStoredValueRemovalClears),
	)
	return diags
}
