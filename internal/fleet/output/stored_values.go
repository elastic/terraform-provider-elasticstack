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

	"github.com/elastic/terraform-provider-elasticstack/generated/kbapi"
	"github.com/elastic/terraform-provider-elasticstack/internal/clients"
	"github.com/hashicorp/terraform-plugin-framework/diag"
)

// Fleet keeps an output's kafka password, ssl.key and service_token in its
// secret store once every Fleet Server supports it. Kibana only manages a
// stored value through the request's `secrets` object: a plain field sent on
// update deletes the stored secret but leaves the output, and every agent
// policy using it, referencing the deleted id. Fleet Server then cannot
// resolve it and agents lose the credential. The resource therefore sends
// these values under `secrets` whenever the stack accepts them there. When
// secret storage is disabled, Kibana copies a `secrets` value back into the
// plain field, so the same request works in both modes.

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
}

func resolveOutputSecretsSupport(ctx context.Context, client *clients.KibanaScopedClient) (outputSecretsSupport, diag.Diagnostics) {
	var diags diag.Diagnostics
	var s outputSecretsSupport

	var d diag.Diagnostics
	s.base, d = client.EnforceMinVersion(ctx, MinVersionOutputSecrets)
	diags.Append(d...)
	s.sslKeyAllTypes, d = client.EnforceMinVersion(ctx, MinVersionOutputSecretsSSLKeyAllTypes)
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

// supportsAny reports whether outputType accepts a `secrets` object at all.
func (s outputSecretsSupport) supportsAny(outputType string) bool {
	return s.sslKey(outputType) || (s.base && outputType == outputTypeRemoteElasticsearch)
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
// its JSON form.
//
// An empty payload leaves the field nil unless sendEmpty is set. Updates set
// it: Fleet deletes a stored value the update does not name, but only
// replaces the output's reference to it when the request carries `secrets`,
// so an explicit empty object keeps a removed value from leaving a dangling
// reference behind.
func setOutputSecrets[T any](dst **T, payload outputSecretsPayload, sendEmpty bool) error {
	if payload.isEmpty() && !sendEmpty {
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
