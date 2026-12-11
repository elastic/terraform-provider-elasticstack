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
	"testing"

	"github.com/elastic/terraform-provider-elasticstack/generated/kbapi"
	"github.com/elastic/terraform-provider-elasticstack/internal/fleet/sslcore"
	"github.com/hashicorp/go-version"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var (
	secretsNone    = outputSecretsSupport{}
	secretsBase    = outputSecretsSupport{base: true}
	secretsAllSSL  = outputSecretsSupport{base: true, sslKeyAllTypes: true}
	testSSLKey     = "client-key"
	testSSLCert    = "client-cert"
	testKafkaPass  = "kafka_password"
	testSvcToken   = "service-token-value"
	allOutputTypes = []string{outputTypeElasticsearch, outputTypeLogstash, outputTypeKafka, outputTypeRemoteElasticsearch}
)

func sslObject(ctx context.Context, t *testing.T, certificate, key *string) types.Object {
	t.Helper()
	obj, diags := types.ObjectValueFrom(ctx, getSslAttrTypes(ctx), outputSslModel{
		Values: sslValues(certificate, key),
	})
	require.False(t, diags.HasError())
	return obj
}

func sslValues(certificate, key *string) sslcore.Values {
	return sslcore.Values{
		Certificate:            types.StringPointerValue(certificate),
		CertificateAuthorities: types.ListNull(types.StringType),
		Key:                    types.StringPointerValue(key),
	}
}

// requestJSON renders a request union the way it is sent to Fleet.
func requestJSON(t *testing.T, union json.Marshaler) map[string]any {
	t.Helper()
	raw, err := union.MarshalJSON()
	require.NoError(t, err)
	var out map[string]any
	require.NoError(t, json.Unmarshal(raw, &out))
	return out
}

func storedValue(body map[string]any, path ...string) (any, bool) {
	cur := body["secrets"]
	for _, p := range path {
		m, ok := cur.(map[string]any)
		if !ok {
			return nil, false
		}
		cur, ok = m[p]
		if !ok {
			return nil, false
		}
	}
	return cur, true
}

func plainSSLKey(body map[string]any) (any, bool) {
	ssl, ok := body["ssl"].(map[string]any)
	if !ok {
		return nil, false
	}
	v, ok := ssl["key"]
	return v, ok
}

func baseOutput(outputType string, sslObj types.Object) outputModel {
	hosts := map[string]string{
		outputTypeElasticsearch:       "https://es:9200",
		outputTypeRemoteElasticsearch: "https://remote-es:9200",
		outputTypeLogstash:            "logstash:5044",
		outputTypeKafka:               "kafka:9092",
	}
	return outputModel{
		OutputID: types.StringValue("output-id"),
		Name:     types.StringValue("output"),
		Type:     types.StringValue(outputType),
		Hosts:    types.ListValueMust(types.StringType, []attr.Value{types.StringValue(hosts[outputType])}),
		Ssl:      sslObj,
	}
}

func buildRequests(ctx context.Context, t *testing.T, m outputModel, sec outputSecretsSupport) map[string]map[string]any {
	t.Helper()
	create, diags := m.toAPICreateModel(ctx, sec)
	require.False(t, diags.HasError(), "%v", diags)
	update, diags := m.toAPIUpdateModel(ctx, sec)
	require.False(t, diags.HasError(), "%v", diags)
	return map[string]map[string]any{
		"create": requestJSON(t, create),
		"update": requestJSON(t, update),
	}
}

func TestOutputSecretsSupport_sslKey(t *testing.T) {
	t.Parallel()

	for _, outputType := range allOutputTypes {
		assert.False(t, secretsNone.sslKey(outputType), outputType)
		assert.True(t, secretsAllSSL.sslKey(outputType), outputType)
	}
	assert.True(t, secretsBase.sslKey(outputTypeKafka))
	assert.True(t, secretsBase.sslKey(outputTypeLogstash))
	assert.False(t, secretsBase.sslKey(outputTypeElasticsearch))
	assert.False(t, secretsBase.sslKey(outputTypeRemoteElasticsearch))
	assert.False(t, secretsAllSSL.sslKey("otlp"))
}

func TestKafkaRequest_sendsStoredValuesUnderSecrets(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	m := baseOutput(outputTypeKafka, sslObject(ctx, t, &testSSLCert, &testSSLKey))
	kafka := baseTestKafkaModel(ctx)
	kafka.Password = types.StringValue(testKafkaPass)
	m.Kafka = mustKafkaObject(ctx, t, kafka)

	for name, body := range buildRequests(ctx, t, m, secretsBase) {
		_, hasPlainPassword := body["password"]
		assert.False(t, hasPlainPassword, "%s: plain password must be omitted", name)
		v, ok := storedValue(body, "password")
		require.True(t, ok, "%s: secrets.password missing", name)
		assert.Equal(t, testKafkaPass, v, name)

		_, hasPlainKey := plainSSLKey(body)
		assert.False(t, hasPlainKey, "%s: plain ssl.key must be omitted", name)
		v, ok = storedValue(body, "ssl", "key")
		require.True(t, ok, "%s: secrets.ssl.key missing", name)
		assert.Equal(t, testSSLKey, v, name)

		ssl, ok := body["ssl"].(map[string]any)
		require.True(t, ok, name)
		assert.Equal(t, testSSLCert, ssl["certificate"], "%s: other ssl fields stay plain", name)
		assert.Equal(t, "kafka_user", body["username"], name)
	}
}

func TestKafkaRequest_withoutSecretsSupportSendsPlainFields(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	m := baseOutput(outputTypeKafka, sslObject(ctx, t, nil, &testSSLKey))
	kafka := baseTestKafkaModel(ctx)
	kafka.Password = types.StringValue(testKafkaPass)
	m.Kafka = mustKafkaObject(ctx, t, kafka)

	for name, body := range buildRequests(ctx, t, m, secretsNone) {
		assert.Equal(t, testKafkaPass, body["password"], name)
		v, ok := plainSSLKey(body)
		require.True(t, ok, name)
		assert.Equal(t, testSSLKey, v, name)
		_, hasSecrets := body["secrets"]
		assert.False(t, hasSecrets, name)
	}
}

func TestRequest_withoutStoredValues(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	kafkaNoAuth := baseOutput(outputTypeKafka, types.ObjectNull(getSslAttrTypes(ctx)))
	kafka := baseTestKafkaModel(ctx)
	kafka.AuthType = types.StringValue("none")
	kafka.Username = types.StringNull()
	kafka.Password = types.StringNull()
	kafkaNoAuth.Kafka = mustKafkaObject(ctx, t, kafka)

	elasticsearch := baseOutput(outputTypeElasticsearch, types.ObjectNull(getSslAttrTypes(ctx)))

	cases := []struct {
		name  string
		model outputModel
		sec   outputSecretsSupport
	}{
		{name: "kafka, stored values supported", model: kafkaNoAuth, sec: secretsBase},
		{name: "kafka, stored values unsupported", model: kafkaNoAuth, sec: secretsNone},
		{name: "elasticsearch, 9.1+", model: elasticsearch, sec: secretsAllSSL},
		{name: "elasticsearch, below 9.1", model: elasticsearch, sec: secretsBase},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			for name, body := range buildRequests(ctx, t, tc.model, tc.sec) {
				_, hasSecrets := body["secrets"]
				assert.False(t, hasSecrets, "%s sends no secrets object", name)
				_, hasPlainPassword := body["password"]
				assert.False(t, hasPlainPassword, name)
			}
		})
	}
}

func TestRemovedStoredValueFields(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	withPassword := baseOutput(outputTypeKafka, types.ObjectNull(getSslAttrTypes(ctx)))
	withPassword.Kafka = mustKafkaObject(ctx, t, baseTestKafkaModel(ctx))

	noAuth := baseTestKafkaModel(ctx)
	noAuth.AuthType = types.StringValue("none")
	noAuth.Username = types.StringNull()
	noAuth.Password = types.StringNull()
	withoutPassword := baseOutput(outputTypeKafka, types.ObjectNull(getSslAttrTypes(ctx)))
	withoutPassword.Kafka = mustKafkaObject(ctx, t, noAuth)

	logstashWithKey := baseOutput(outputTypeLogstash, sslObject(ctx, t, nil, &testSSLKey))
	logstashWithoutKey := baseOutput(outputTypeLogstash, types.ObjectNull(getSslAttrTypes(ctx)))

	remoteWithToken := baseOutput(outputTypeRemoteElasticsearch, types.ObjectNull(getSslAttrTypes(ctx)))
	remoteWithToken.ServiceToken = types.StringValue("token")
	remoteWithoutToken := baseOutput(outputTypeRemoteElasticsearch, types.ObjectNull(getSslAttrTypes(ctx)))

	cases := []struct {
		name  string
		prior *outputModel
		plan  outputModel
		want  []string
	}{
		{name: "create has no prior state", prior: nil, plan: withoutPassword},
		{name: "kafka password removed", prior: &withPassword, plan: withoutPassword, want: []string{"kafka.password"}},
		{name: "kafka password kept", prior: &withPassword, plan: withPassword},
		{name: "kafka password added", prior: &withoutPassword, plan: withPassword},
		{name: "ssl.key removed", prior: &logstashWithKey, plan: logstashWithoutKey, want: []string{"ssl.key"}},
		{name: "service_token removed", prior: &remoteWithToken, plan: remoteWithoutToken, want: []string{"service_token"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, diags := removedStoredValueFields(ctx, tc.prior, tc.plan)
			require.False(t, diags.HasError(), "%v", diags)
			assert.Equal(t, tc.want, got)
		})
	}
}

type fakeVersionEnforcer struct {
	serverVersion *version.Version
	calls         int
}

func (f *fakeVersionEnforcer) EnforceMinVersion(_ context.Context, minVersion *version.Version) (bool, diag.Diagnostics) {
	f.calls++
	return f.serverVersion.GreaterThanOrEqual(minVersion), nil
}

func TestWarnRemovedStoredValues(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	withPassword := baseOutput(outputTypeKafka, types.ObjectNull(getSslAttrTypes(ctx)))
	withPassword.Kafka = mustKafkaObject(ctx, t, baseTestKafkaModel(ctx))

	noAuth := baseTestKafkaModel(ctx)
	noAuth.AuthType = types.StringValue("none")
	noAuth.Username = types.StringNull()
	noAuth.Password = types.StringNull()
	withoutPassword := baseOutput(outputTypeKafka, types.ObjectNull(getSslAttrTypes(ctx)))
	withoutPassword.Kafka = mustKafkaObject(ctx, t, noAuth)

	cases := []struct {
		name        string
		server      string
		prior       *outputModel
		plan        outputModel
		wantWarning bool
		wantCalls   int
	}{
		{name: "removal on 9.5.6 warns", server: "9.5.6", prior: &withPassword, plan: withoutPassword, wantWarning: true, wantCalls: 1},
		{name: "removal on 9.5.7 is silent", server: "9.5.7", prior: &withPassword, plan: withoutPassword, wantCalls: 1},
		{name: "no removal skips the version check", server: "9.5.6", prior: &withPassword, plan: withPassword},
		{name: "create skips the version check", server: "9.5.6", prior: nil, plan: withPassword},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			client := &fakeVersionEnforcer{serverVersion: version.Must(version.NewVersion(tc.server))}
			diags := warnRemovedStoredValues(ctx, client, tc.prior, tc.plan)
			require.False(t, diags.HasError(), "%v", diags)
			assert.Equal(t, tc.wantCalls, client.calls)
			if !tc.wantWarning {
				assert.Empty(t, diags)
				return
			}
			require.Len(t, diags, 1)
			assert.Equal(t, diag.SeverityWarning, diags[0].Severity())
			assert.Equal(t, "Removed value may leave a dangling reference in Fleet", diags[0].Summary())
			assert.Contains(t, diags[0].Detail(), "kafka.password")
			assert.Contains(t, diags[0].Detail(), MinVersionOutputStoredValueRemovalClears.String())
		})
	}
}

func TestLogstashRequest_sslKeyOnlyKeepsEmptySSLObject(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	m := baseOutput(outputTypeLogstash, sslObject(ctx, t, nil, &testSSLKey))

	for name, body := range buildRequests(ctx, t, m, secretsBase) {
		v, ok := storedValue(body, "ssl", "key")
		require.True(t, ok, name)
		assert.Equal(t, testSSLKey, v, name)
		ssl, ok := body["ssl"].(map[string]any)
		require.True(t, ok, "%s: ssl must be sent so Fleet replaces a saved plain key", name)
		assert.Empty(t, ssl, name)
	}

	for name, body := range buildRequests(ctx, t, m, secretsNone) {
		v, ok := plainSSLKey(body)
		require.True(t, ok, name)
		assert.Equal(t, testSSLKey, v, name)
		_, hasSecrets := body["secrets"]
		assert.False(t, hasSecrets, name)
	}
}

func TestElasticsearchRequest_sslKeyGatedOnAllTypesSupport(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	m := baseOutput(outputTypeElasticsearch, sslObject(ctx, t, &testSSLCert, &testSSLKey))

	for name, body := range buildRequests(ctx, t, m, secretsBase) {
		v, ok := plainSSLKey(body)
		require.True(t, ok, "%s: 8.x Fleet rejects secrets on elasticsearch outputs", name)
		assert.Equal(t, testSSLKey, v, name)
		_, hasSecrets := body["secrets"]
		assert.False(t, hasSecrets, name)
	}

	for name, body := range buildRequests(ctx, t, m, secretsAllSSL) {
		_, hasPlainKey := plainSSLKey(body)
		assert.False(t, hasPlainKey, name)
		v, ok := storedValue(body, "ssl", "key")
		require.True(t, ok, name)
		assert.Equal(t, testSSLKey, v, name)
	}
}

func TestRemoteElasticsearchRequest_storedValues(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	m := baseOutput(outputTypeRemoteElasticsearch, sslObject(ctx, t, &testSSLCert, &testSSLKey))
	m.ServiceToken = types.StringValue(testSvcToken)

	for name, body := range buildRequests(ctx, t, m, secretsBase) {
		_, hasPlainToken := body["service_token"]
		assert.False(t, hasPlainToken, name)
		v, ok := storedValue(body, "service_token")
		require.True(t, ok, name)
		assert.Equal(t, testSvcToken, v, name)
		v, ok = plainSSLKey(body)
		require.True(t, ok, "%s: ssl.key stays plain below 9.1", name)
		assert.Equal(t, testSSLKey, v, name)
	}

	for name, body := range buildRequests(ctx, t, m, secretsAllSSL) {
		v, ok := storedValue(body, "service_token")
		require.True(t, ok, name)
		assert.Equal(t, testSvcToken, v, name)
		v, ok = storedValue(body, "ssl", "key")
		require.True(t, ok, name)
		assert.Equal(t, testSSLKey, v, name)
		_, hasPlainKey := plainSSLKey(body)
		assert.False(t, hasPlainKey, name)
	}

	for name, body := range buildRequests(ctx, t, m, secretsNone) {
		assert.Equal(t, testSvcToken, body["service_token"], name)
		_, hasSecrets := body["secrets"]
		assert.False(t, hasSecrets, name)
	}
}

// Fleet answers with secrets.<path> = {id} and no plain value once it stores
// the value; the configured value must survive in state.
func TestFromAPI_preservesStoredValuesFromConfig(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	t.Run("logstash ssl.key with other ssl fields", func(t *testing.T) {
		t.Parallel()
		m := baseOutput(outputTypeLogstash, sslObject(ctx, t, &testSSLCert, &testSSLKey))
		diags := m.fromAPILogstashModel(ctx, &kbapi.KibanaHTTPAPIsOutputResponseLogstash{
			Type:  kbapi.KibanaHTTPAPIsOutputResponseLogstashTypeLogstash,
			Name:  "output",
			Hosts: []string{"logstash:5044"},
			Ssl:   &kbapi.KibanaHTTPAPIsOutputResponseSsl{Certificate: &testSSLCert},
		})
		require.False(t, diags.HasError(), "%v", diags)
		got := readSSL(ctx, t, m.Ssl)
		assert.Equal(t, testSSLKey, got.Key.ValueString())
		assert.Equal(t, testSSLCert, got.Certificate.ValueString())
	})

	t.Run("logstash ssl.key only, response without ssl", func(t *testing.T) {
		t.Parallel()
		m := baseOutput(outputTypeLogstash, sslObject(ctx, t, nil, &testSSLKey))
		diags := m.fromAPILogstashModel(ctx, &kbapi.KibanaHTTPAPIsOutputResponseLogstash{
			Type:  kbapi.KibanaHTTPAPIsOutputResponseLogstashTypeLogstash,
			Name:  "output",
			Hosts: []string{"logstash:5044"},
		})
		require.False(t, diags.HasError(), "%v", diags)
		got := readSSL(ctx, t, m.Ssl)
		assert.Equal(t, testSSLKey, got.Key.ValueString())
	})

	t.Run("plain ssl.key in response wins", func(t *testing.T) {
		t.Parallel()
		m := baseOutput(outputTypeLogstash, sslObject(ctx, t, nil, &testSSLKey))
		other := "key-from-fleet"
		diags := m.fromAPILogstashModel(ctx, &kbapi.KibanaHTTPAPIsOutputResponseLogstash{
			Type:  kbapi.KibanaHTTPAPIsOutputResponseLogstashTypeLogstash,
			Name:  "output",
			Hosts: []string{"logstash:5044"},
			Ssl:   &kbapi.KibanaHTTPAPIsOutputResponseSsl{Key: &other},
		})
		require.False(t, diags.HasError(), "%v", diags)
		assert.Equal(t, other, readSSL(ctx, t, m.Ssl).Key.ValueString())
	})

	t.Run("import keeps ssl null", func(t *testing.T) {
		t.Parallel()
		m := outputModel{OutputID: types.StringValue("output-id"), Ssl: types.ObjectNull(getSslAttrTypes(ctx))}
		diags := m.fromAPILogstashModel(ctx, &kbapi.KibanaHTTPAPIsOutputResponseLogstash{
			Type:  kbapi.KibanaHTTPAPIsOutputResponseLogstashTypeLogstash,
			Name:  "output",
			Hosts: []string{"logstash:5044"},
		})
		require.False(t, diags.HasError(), "%v", diags)
		assert.True(t, m.Ssl.IsNull())
	})

	t.Run("kafka password", func(t *testing.T) {
		t.Parallel()
		m := baseOutput(outputTypeKafka, types.ObjectNull(getSslAttrTypes(ctx)))
		kafka := baseTestKafkaModel(ctx)
		kafka.Password = types.StringValue(testKafkaPass)
		m.Kafka = mustKafkaObject(ctx, t, kafka)
		diags := m.fromAPIKafkaModel(ctx, &kbapi.KibanaHTTPAPIsOutputResponseKafka{
			Type:     kbapi.KibanaHTTPAPIsOutputResponseKafkaTypeKafka,
			Name:     "output",
			Hosts:    []string{"kafka:9092"},
			AuthType: kbapi.KibanaHTTPAPIsOutputResponseKafkaAuthTypeUserPass,
			Username: new("kafka_user"),
		})
		require.False(t, diags.HasError(), "%v", diags)
		var got outputKafkaModel
		require.False(t, m.Kafka.As(ctx, &got, basetypes.ObjectAsOptions{}).HasError())
		assert.Equal(t, testKafkaPass, got.Password.ValueString())
	})

	t.Run("remote_elasticsearch service_token", func(t *testing.T) {
		t.Parallel()
		m := baseOutput(outputTypeRemoteElasticsearch, types.ObjectNull(getSslAttrTypes(ctx)))
		m.ServiceToken = types.StringValue(testSvcToken)
		diags := m.fromAPIRemoteElasticsearchModel(ctx, &kbapi.KibanaHTTPAPIsOutputResponseRemoteElasticsearch{
			Type:  kbapi.KibanaHTTPAPIsOutputResponseRemoteElasticsearchTypeRemoteElasticsearch,
			Name:  "output",
			Hosts: []string{"https://remote-es:9200"},
		})
		require.False(t, diags.HasError(), "%v", diags)
		assert.Equal(t, testSvcToken, m.ServiceToken.ValueString())
	})
}

func readSSL(ctx context.Context, t *testing.T, obj types.Object) outputSslModel {
	t.Helper()
	require.False(t, obj.IsNull(), "ssl must not be null")
	var m outputSslModel
	require.False(t, obj.As(ctx, &m, basetypes.ObjectAsOptions{}).HasError())
	return m
}
