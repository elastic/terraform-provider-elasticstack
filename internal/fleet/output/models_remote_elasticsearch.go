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

	"github.com/elastic/terraform-provider-elasticstack/generated/kbapi"
	"github.com/elastic/terraform-provider-elasticstack/internal/utils/typeutils"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func (model *outputModel) fromAPIRemoteElasticsearchModel(ctx context.Context, data *kbapi.KibanaHTTPAPIsOutputResponseRemoteElasticsearch) (diags diag.Diagnostics) {
	diags = model.fromAPICommonFields(ctx, commonOutputReadData{
		id:                   data.Id,
		name:                 data.Name,
		outputType:           string(data.Type),
		hosts:                data.Hosts,
		caSha256:             data.CaSha256,
		caTrustedFingerprint: data.CaTrustedFingerprint,
		isDefault:            data.IsDefault,
		isDefaultMonitoring:  data.IsDefaultMonitoring,
		configYaml:           data.ConfigYaml,
		ssl:                  data.Ssl,
	})

	// Preserve configured secret when Fleet omits/redacts it in read responses.
	model.ServiceToken = typeutils.PreserveRedactedSecret(data.ServiceToken, model.ServiceToken)

	model.SyncIntegrations = types.BoolPointerValue(data.SyncIntegrations)
	model.SyncUninstalledIntegrations = types.BoolPointerValue(data.SyncUninstalledIntegrations)
	model.WriteToLogsStreams = types.BoolPointerValue(data.WriteToLogsStreams)
	model.Preset = typeutils.StringishPointerValue(data.Preset)

	return
}

func (model outputModel) toAPICreateRemoteElasticsearchModel(ctx context.Context, sec outputSecretsSupport) (kbapi.NewOutputUnion, diag.Diagnostics) {
	var diags diag.Diagnostics
	f := model.buildCommonNewOutput(ctx, &diags)
	if diags.HasError() {
		return kbapi.NewOutputUnion{}, diags
	}

	var secrets outputSecretsPayload
	ssl := moveSSLKeyToSecrets(f.Ssl, sec.sslKey(outputTypeRemoteElasticsearch), &secrets)
	serviceToken := moveToSecrets(model.ServiceToken.ValueStringPointer(), sec.base, &secrets.ServiceToken)

	body := kbapi.KibanaHTTPAPIsNewOutputRemoteElasticsearch{
		Type:                        kbapi.KibanaHTTPAPIsNewOutputRemoteElasticsearchTypeRemoteElasticsearch,
		CaSha256:                    f.CaSha256,
		CaTrustedFingerprint:        f.CaTrustedFingerprint,
		ConfigYaml:                  f.ConfigYaml,
		Hosts:                       f.Hosts,
		Id:                          f.ID,
		IsDefault:                   f.IsDefault,
		IsDefaultMonitoring:         f.IsDefaultMonitoring,
		Name:                        f.Name,
		Preset:                      (*kbapi.KibanaHTTPAPIsNewOutputRemoteElasticsearchPreset)(typeutils.OptionalString(model.Preset)),
		ServiceToken:                serviceToken,
		Ssl:                         ssl,
		SyncIntegrations:            model.SyncIntegrations.ValueBoolPointer(),
		SyncUninstalledIntegrations: model.SyncUninstalledIntegrations.ValueBoolPointer(),
		WriteToLogsStreams:          model.WriteToLogsStreams.ValueBoolPointer(),
	}

	if err := setOutputSecrets(&body.Secrets, secrets, false); err != nil {
		diags.AddError("Failed to build secrets request", err.Error())
		return kbapi.NewOutputUnion{}, diags
	}

	var union kbapi.NewOutputUnion
	err := union.FromKibanaHTTPAPIsNewOutputRemoteElasticsearch(body)
	if err != nil {
		diags.AddError(err.Error(), "")
		return kbapi.NewOutputUnion{}, diags
	}

	return union, diags
}

func (model outputModel) toAPIUpdateRemoteElasticsearchModel(ctx context.Context, sec outputSecretsSupport) (kbapi.UpdateOutputUnion, diag.Diagnostics) {
	var diags diag.Diagnostics
	f := model.buildCommonUpdateOutput(ctx, &diags)
	if diags.HasError() {
		return kbapi.UpdateOutputUnion{}, diags
	}

	var secrets outputSecretsPayload
	ssl := moveSSLKeyToSecrets(f.Ssl, sec.sslKey(outputTypeRemoteElasticsearch), &secrets)
	serviceToken := moveToSecrets(model.ServiceToken.ValueStringPointer(), sec.base, &secrets.ServiceToken)

	body := kbapi.KibanaHTTPAPIsUpdateOutputRemoteElasticsearch{
		Type: func() *kbapi.KibanaHTTPAPIsUpdateOutputRemoteElasticsearchType {
			outputType := kbapi.KibanaHTTPAPIsUpdateOutputRemoteElasticsearchTypeRemoteElasticsearch
			return &outputType
		}(),
		CaSha256:                    f.CaSha256,
		CaTrustedFingerprint:        f.CaTrustedFingerprint,
		ConfigYaml:                  f.ConfigYaml,
		Hosts:                       f.Hosts,
		IsDefault:                   f.IsDefault,
		IsDefaultMonitoring:         f.IsDefaultMonitoring,
		Name:                        f.Name,
		Preset:                      (*kbapi.KibanaHTTPAPIsUpdateOutputRemoteElasticsearchPreset)(typeutils.OptionalString(model.Preset)),
		ServiceToken:                serviceToken,
		Ssl:                         ssl,
		SyncIntegrations:            model.SyncIntegrations.ValueBoolPointer(),
		SyncUninstalledIntegrations: model.SyncUninstalledIntegrations.ValueBoolPointer(),
		WriteToLogsStreams:          model.WriteToLogsStreams.ValueBoolPointer(),
	}

	if err := setOutputSecrets(&body.Secrets, secrets, sec.supportsAny(outputTypeRemoteElasticsearch)); err != nil {
		diags.AddError("Failed to build secrets request", err.Error())
		return kbapi.UpdateOutputUnion{}, diags
	}

	var union kbapi.UpdateOutputUnion
	err := union.FromKibanaHTTPAPIsUpdateOutputRemoteElasticsearch(body)
	if err != nil {
		diags.AddError(err.Error(), "")
		return kbapi.UpdateOutputUnion{}, diags
	}

	return union, diags
}
