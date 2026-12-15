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

package elasticdefendintegrationpolicy

import (
	"github.com/elastic/terraform-provider-elasticstack/internal/kibana/kbschema"
	providerschema "github.com/elastic/terraform-provider-elasticstack/internal/schema"
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/objectdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func resourceSchema() schema.Schema {
	return schema.Schema{
		Description: "Manages an Elastic Defend Fleet integration policy (package policy for the `endpoint` package). " +
			"Uses a two-phase create (bootstrap then finalize) and preserves server-managed payloads such as " +
			"`artifact_manifest` and the package policy `version` in private state.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "The ID of this resource.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"policy_id": schema.StringAttribute{
				Description: "Unique identifier of the Elastic Defend integration policy. Used as the import key. " +
					"When set, the policy is created with this ID; otherwise Kibana assigns one. Changing it forces replacement.",
				Computed: true,
				Optional: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
					stringplanmodifier.UseStateForUnknown(),
				},
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
			"name": schema.StringAttribute{
				Description: "The name of the integration policy.",
				Required:    true,
			},
			"namespace": schema.StringAttribute{
				Description: "The namespace of the integration policy.",
				Required:    true,
			},
			"agent_policy_id": schema.StringAttribute{
				Description: "ID of the agent policy. Conflicts with agent_policy_ids.",
				Optional:    true,
				Validators: []validator.String{
					stringvalidator.ConflictsWith(path.Root("agent_policy_ids").Expression()),
				},
			},
			"agent_policy_ids": schema.ListAttribute{
				Description: "List of agent policy IDs. Requires Elastic Stack >= 8.15.0. Conflicts with agent_policy_id.",
				ElementType: types.StringType,
				Optional:    true,
				Validators: []validator.List{
					listvalidator.ConflictsWith(path.Root("agent_policy_id").Expression()),
					listvalidator.SizeAtLeast(1),
				},
			},
			"additional_datastreams_permissions": schema.ListAttribute{
				Description: "Additional data stream permissions granted to the integration policy, for example `logs-nginx-*`. " +
					"Requires Elastic Stack >= 9.1.0. Removing this attribute from configuration does not revoke previously " +
					"granted permissions on the server; set it to `[]` to clear them.",
				ElementType: types.StringType,
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.List{
					listplanmodifier.UseStateForUnknown(),
				},
			},
			"description": schema.StringAttribute{
				Description: "The description of the integration policy.",
				Optional:    true,
			},
			attrEnabled: schema.BoolAttribute{
				Description: "Enable the integration policy.",
				Computed:    true,
				Optional:    true,
				Default:     booldefault.StaticBool(true),
			},
			"force": schema.BoolAttribute{
				Description: "Force operations, such as creation and deletion, to occur.",
				Optional:    true,
			},
			"integration_version": schema.StringAttribute{
				Description: "The version of the Elastic Defend integration package.",
				Required:    true,
			},
			"space_ids": kbschema.SpaceIDsAttribute("The Kibana space IDs where this integration policy is available. " +
				"When set, must match the space_ids of the referenced agent policy. " +
				"If not set, will be inherited from the agent policy."),
			attrPreset: schema.StringAttribute{
				Description: "Elastic Defend preset configuration. Maps to `endpointConfig.preset` in the Defend API. " +
					"Common values include `\"NGAv1\"`, `\"NGAV\"`, `\"dataCollection\"`, `\"EDRComplete\"`, `\"EDREssential\"`.",
				Optional: true,
			},
			"advanced_settings": schema.MapAttribute{
				Description: "Elastic Defend advanced settings as a map of setting name to value. Keys use Elastic's " +
					"documented dot notation with OS prefix (for example `linux.advanced.artifacts.global.base_url`). " +
					"See https://www.elastic.co/docs/reference/security/defend-advanced-settings for available settings. " +
					"When set, this map owns the advanced settings of every OS. Removing the attribute does not clear values " +
					"stored on the server; set `advanced_settings = {}` to clear them.",
				ElementType: types.StringType,
				Optional:    true,
			},
			"policy": policySchema(),
		},

		Blocks: map[string]schema.Block{
			"kibana_connection": providerschema.GetKbFWConnectionBlock(),
		}}
}

func policySchema() schema.Attribute {
	return schema.SingleNestedAttribute{
		Description: "Elastic Defend policy configuration.",
		Required:    true,
		Attributes: map[string]schema.Attribute{
			policyOSWindows: windowsPolicySchema(),
			policyOSMac:     macPolicySchema(),
			policyOSLinux:   linuxPolicySchema(),
		},
	}
}

func popupItemSchema() schema.SingleNestedAttribute {
	return schema.SingleNestedAttribute{
		Computed: true,
		Optional: true,
		Default:  objectdefault.StaticValue(popupItemDefaultValue()),
		Attributes: map[string]schema.Attribute{
			attrMessage: schema.StringAttribute{
				Description: "The popup message text.",
				Computed:    true,
				Default:     stringdefault.StaticString(""),
				Optional:    true,
			},
			attrEnabled: schema.BoolAttribute{
				Description: "Whether the popup notification is enabled.",
				Computed:    true,
				Default:     booldefault.StaticBool(false),
				Optional:    true,
			},
		},
	}
}

func protectionModeSchema(description string) schema.SingleNestedAttribute {
	return schema.SingleNestedAttribute{
		Computed:    true,
		Optional:    true,
		Description: description,
		Default:     objectdefault.StaticValue(protectionModeDefaultValue()),
		Attributes: map[string]schema.Attribute{
			attrMode: schema.StringAttribute{
				Description: descProtectionMode,
				Computed:    true,
				Default:     stringdefault.StaticString("off"),
				Optional:    true,
				Validators: []validator.String{
					stringvalidator.OneOf("off", "detect", "prevent"),
				},
			},
			attrSupported: schema.BoolAttribute{
				Description: descProtectionSupported,
				Computed:    true,
				Default:     booldefault.StaticBool(true),
				Optional:    true,
			},
		},
	}
}

func behaviorProtectionSchema(description string) schema.SingleNestedAttribute {
	return schema.SingleNestedAttribute{
		Computed:    true,
		Optional:    true,
		Description: description,
		Default:     objectdefault.StaticValue(behaviorProtectionDefaultValue()),
		Attributes: map[string]schema.Attribute{
			attrMode: schema.StringAttribute{
				Description: descProtectionMode,
				Computed:    true,
				Default:     stringdefault.StaticString("off"),
				Optional:    true,
				Validators: []validator.String{
					stringvalidator.OneOf("off", "detect", "prevent"),
				},
			},
			attrSupported: schema.BoolAttribute{
				Description: descProtectionSupported,
				Computed:    true,
				Default:     booldefault.StaticBool(true),
				Optional:    true,
			},
			attrReputationService: schema.BoolAttribute{
				Description: "Whether reputation service is enabled.",
				Computed:    true,
				Default:     booldefault.StaticBool(false),
				Optional:    true,
			},
		},
	}
}

func memoryProtectionSchema(description string) schema.SingleNestedAttribute {
	return schema.SingleNestedAttribute{
		Computed:    true,
		Optional:    true,
		Description: description,
		Default:     objectdefault.StaticValue(memoryProtectionDefaultValue()),
		Attributes: map[string]schema.Attribute{
			attrMode: schema.StringAttribute{
				Description: descProtectionMode,
				Computed:    true,
				Default:     stringdefault.StaticString("off"),
				Optional:    true,
				Validators: []validator.String{
					stringvalidator.OneOf("off", "detect", "prevent"),
				},
			},
			attrSupported: schema.BoolAttribute{
				Description: descProtectionSupported,
				Computed:    true,
				Default:     booldefault.StaticBool(true),
				Optional:    true,
			},
			attrCustomYara: schema.BoolAttribute{
				Description: "Whether custom YARA signatures are enabled for memory protection.",
				Optional:    true,
			},
		},
	}
}

func deviceControlSchema(description string) schema.SingleNestedAttribute {
	return schema.SingleNestedAttribute{
		Description: description,
		Optional:    true,
		Attributes: map[string]schema.Attribute{
			attrEnabled: schema.BoolAttribute{
				Description: "Whether device control is enabled.",
				Optional:    true,
			},
			attrUsbStorage: schema.StringAttribute{
				Description: "Access level for USB storage devices. Valid values: `\"audit\"`, `\"read_only\"`, `\"no_execute\"`, `\"deny_all\"`.",
				Optional:    true,
				Validators: []validator.String{
					stringvalidator.OneOf("audit", "read_only", "no_execute", "deny_all"),
				},
			},
		},
	}
}

func popupItemDefaultValue() types.Object {
	return types.ObjectValueMust(popupItemAttrTypes(), map[string]attr.Value{
		attrMessage: types.StringValue(""),
		attrEnabled: types.BoolValue(false),
	})
}

func protectionModeDefaultValue() types.Object {
	return types.ObjectValueMust(protectionModeAttrTypes(), map[string]attr.Value{
		attrMode:      types.StringValue("off"),
		attrSupported: types.BoolValue(true),
	})
}

func memoryProtectionDefaultValue() types.Object {
	return types.ObjectValueMust(memoryProtectionAttrTypes(), map[string]attr.Value{
		attrMode:       types.StringValue("off"),
		attrSupported:  types.BoolValue(true),
		attrCustomYara: types.BoolNull(),
	})
}

func behaviorProtectionDefaultValue() types.Object {
	return types.ObjectValueMust(behaviorProtectionAttrTypes(), map[string]attr.Value{
		attrMode:              types.StringValue("off"),
		attrSupported:         types.BoolValue(true),
		attrReputationService: types.BoolValue(false),
	})
}

func antivirusRegistrationDefaultValue() types.Object {
	return types.ObjectValueMust(antivirusRegistrationAttrTypes(), map[string]attr.Value{
		attrMode:    types.StringValue("disabled"),
		attrEnabled: types.BoolValue(false),
	})
}

func credentialHardeningDefaultValue() types.Object {
	return types.ObjectValueMust(credentialHardeningAttrTypes(), map[string]attr.Value{
		attrEnabled: types.BoolValue(false),
	})
}

func attackSurfaceReductionDefaultValue() types.Object {
	return types.ObjectValueMust(attackSurfaceReductionAttrTypes(), map[string]attr.Value{
		attrCredentialHardening: credentialHardeningDefaultValue(),
	})
}

func windowsPopupDefaultValue() types.Object {
	return types.ObjectValueMust(windowsPopupAttrTypes(), map[string]attr.Value{
		attrMalware:            popupItemDefaultValue(),
		attrRansomware:         popupItemDefaultValue(),
		attrMemoryProtection:   popupItemDefaultValue(),
		attrBehaviorProtection: popupItemDefaultValue(),
		attrDeviceControl:      popupItemDefaultValue(),
	})
}

func windowsPolicySchema() schema.Attribute {
	return schema.SingleNestedAttribute{
		Description: "Windows-specific Elastic Defend policy settings. " +
			"Leaving this OS unconfigured keeps it null in state even though Kibana stores a default block for it. `terraform import` populates every OS block the server has. A legacy policy whose stored data is missing OS blocks is repaired by the next apply that performs an update (for example a trivial change to `description`), not by an apply with an empty plan or by `-replace`, which recreates the policy.",
		Optional: true,
		Attributes: map[string]schema.Attribute{
			attrEvents: schema.SingleNestedAttribute{
				Description: "Windows event collection settings.",
				Optional:    true,
				Attributes: map[string]schema.Attribute{
					attrProcess: schema.BoolAttribute{
						Description: descCollectProcessEvents,
						Optional:    true,
					},
					attrNetwork: schema.BoolAttribute{
						Description: descCollectNetworkEvents,
						Optional:    true,
					},
					attrFile: schema.BoolAttribute{
						Description: descCollectFileEvents,
						Optional:    true,
					},
					attrDllAndDriverLoad: schema.BoolAttribute{
						Description: "Collect DLL and driver load events.",
						Optional:    true,
					},
					attrDNS: schema.BoolAttribute{
						Description: descCollectDNSEvents,
						Optional:    true,
					},
					attrRegistry: schema.BoolAttribute{
						Description: "Collect registry events.",
						Optional:    true,
					},
					attrSecurity: schema.BoolAttribute{
						Description: "Collect security events.",
						Optional:    true,
					},
					attrAuthentication: schema.BoolAttribute{
						Description: "Collect authentication events.",
						Optional:    true,
					},
					attrCredentialAccess: schema.BoolAttribute{
						Description: "Collect credential access events.",
						Optional:    true,
					},
				},
			},
			attrMalware: schema.SingleNestedAttribute{
				Description: "Windows malware protection settings.",
				Optional:    true,
				Attributes: map[string]schema.Attribute{
					attrMode: schema.StringAttribute{
						Description: descMalwareMode,
						Optional:    true,
						Validators: []validator.String{
							stringvalidator.OneOf("off", "detect", "prevent"),
						},
					},
					attrBlocklist: schema.BoolAttribute{
						Description: descBlocklistEnabled,
						Optional:    true,
					},
					attrOnWriteScan: schema.BoolAttribute{
						Description: descOnWriteScan,
						Optional:    true,
					},
					attrNotifyUser: schema.BoolAttribute{
						Description: "Whether to notify the user on malware detection.",
						Optional:    true,
					},
				},
			},
			attrRansomware:         protectionModeSchema("Windows ransomware protection settings."),
			attrMemoryProtection:   memoryProtectionSchema("Windows memory protection settings."),
			attrBehaviorProtection: behaviorProtectionSchema("Windows behavior protection settings."),
			attrDeviceControl:      deviceControlSchema("Windows device control settings."),
			attrPopup: schema.SingleNestedAttribute{
				Description: "Windows popup notification settings.",
				Computed:    true,
				Optional:    true,
				Default:     objectdefault.StaticValue(windowsPopupDefaultValue()),
				Attributes: map[string]schema.Attribute{
					attrMalware:            popupItemSchema(),
					attrRansomware:         popupItemSchema(),
					attrMemoryProtection:   popupItemSchema(),
					attrBehaviorProtection: popupItemSchema(),
					attrDeviceControl:      popupItemSchema(),
				},
			},
			attrLogging: schema.SingleNestedAttribute{
				Description: "Windows logging settings.",
				Optional:    true,
				Attributes: map[string]schema.Attribute{
					attrFile: schema.StringAttribute{
						Description: descLoggingFileLevel,
						Optional:    true,
						Validators: []validator.String{
							stringvalidator.OneOf("info", "debug", "warning", "error", "critical"),
						},
					},
				},
			},
			attrAntivirusRegistration: schema.SingleNestedAttribute{
				Description: "Windows antivirus registration settings.",
				Computed:    true,
				Optional:    true,
				Default:     objectdefault.StaticValue(antivirusRegistrationDefaultValue()),
				Attributes: map[string]schema.Attribute{
					attrMode: schema.StringAttribute{
						Description: "Antivirus registration mode. Valid values: `\"enabled\"`, `\"disabled\"`, `\"sync_with_malware_prevent\"`.",
						Computed:    true,
						Default:     stringdefault.StaticString("disabled"),
						Optional:    true,
						Validators: []validator.String{
							stringvalidator.OneOf("enabled", "disabled", "sync_with_malware_prevent"),
						},
					},
					attrEnabled: schema.BoolAttribute{
						Description: "Whether antivirus registration is enabled.",
						Computed:    true,
						Default:     booldefault.StaticBool(false),
						Optional:    true,
					},
				},
			},
			attrAttackSurfaceReduction: schema.SingleNestedAttribute{
				Description: "Windows attack surface reduction settings.",
				Computed:    true,
				Optional:    true,
				Default:     objectdefault.StaticValue(attackSurfaceReductionDefaultValue()),
				Attributes: map[string]schema.Attribute{
					attrCredentialHardening: schema.SingleNestedAttribute{
						Description: "Credential hardening settings.",
						Computed:    true,
						Optional:    true,
						Default:     objectdefault.StaticValue(credentialHardeningDefaultValue()),
						Attributes: map[string]schema.Attribute{
							attrEnabled: schema.BoolAttribute{
								Description: "Whether credential hardening is enabled.",
								Computed:    true,
								Default:     booldefault.StaticBool(false),
								Optional:    true,
							},
						},
					},
				},
			},
		},
	}
}

func macPolicySchema() schema.Attribute {
	return schema.SingleNestedAttribute{
		Description: "macOS-specific Elastic Defend policy settings. " +
			"Leaving this OS unconfigured keeps it null in state even though Kibana stores a default block for it. `terraform import` populates every OS block the server has. A legacy policy whose stored data is missing OS blocks is repaired by the next apply that performs an update (for example a trivial change to `description`), not by an apply with an empty plan or by `-replace`, which recreates the policy.",
		Optional: true,
		Attributes: map[string]schema.Attribute{
			attrEvents: schema.SingleNestedAttribute{
				Description: "macOS event collection settings.",
				Optional:    true,
				Attributes: map[string]schema.Attribute{
					attrProcess: schema.BoolAttribute{
						Description: descCollectProcessEvents,
						Optional:    true,
					},
					attrNetwork: schema.BoolAttribute{
						Description: descCollectNetworkEvents,
						Optional:    true,
					},
					attrFile: schema.BoolAttribute{
						Description: descCollectFileEvents,
						Optional:    true,
					},
					attrDNS: schema.BoolAttribute{
						Description: descCollectDNSEvents,
						Optional:    true,
					},
					attrSecurity: schema.BoolAttribute{
						Description: "Collect security events.",
						Optional:    true,
					},
				},
			},
			attrMalware: schema.SingleNestedAttribute{
				Description: "macOS malware protection settings.",
				Optional:    true,
				Attributes: map[string]schema.Attribute{
					attrMode: schema.StringAttribute{
						Description: descMalwareMode,
						Optional:    true,
						Validators: []validator.String{
							stringvalidator.OneOf("off", "detect", "prevent"),
						},
					},
					attrBlocklist: schema.BoolAttribute{
						Description: descBlocklistEnabled,
						Optional:    true,
					},
					attrOnWriteScan: schema.BoolAttribute{
						Description: descOnWriteScan,
						Optional:    true,
					},
					attrNotifyUser: schema.BoolAttribute{
						Description: "Whether to notify the user on malware detection.",
						Optional:    true,
					},
				},
			},
			attrRansomware:         protectionModeSchema("macOS ransomware protection settings."),
			attrMemoryProtection:   memoryProtectionSchema("macOS memory protection settings."),
			attrBehaviorProtection: behaviorProtectionSchema("macOS behavior protection settings."),
			attrDeviceControl:      deviceControlSchema("macOS device control settings."),
			attrPopup: schema.SingleNestedAttribute{
				Description: "macOS popup notification settings.",
				Optional:    true,
				Attributes: map[string]schema.Attribute{
					attrMalware:            popupItemSchema(),
					attrRansomware:         popupItemSchema(),
					attrMemoryProtection:   popupItemSchema(),
					attrBehaviorProtection: popupItemSchema(),
					attrDeviceControl:      popupItemSchema(),
				},
			},
			attrLogging: schema.SingleNestedAttribute{
				Description: "macOS logging settings.",
				Optional:    true,
				Attributes: map[string]schema.Attribute{
					attrFile: schema.StringAttribute{
						Description: descLoggingFileLevel,
						Optional:    true,
						Validators: []validator.String{
							stringvalidator.OneOf("info", "debug", "warning", "error", "critical"),
						},
					},
				},
			},
		},
	}
}

func linuxPolicySchema() schema.Attribute {
	return schema.SingleNestedAttribute{
		Description: "Linux-specific Elastic Defend policy settings. " +
			"Leaving this OS unconfigured keeps it null in state even though Kibana stores a default block for it. `terraform import` populates every OS block the server has. A legacy policy whose stored data is missing OS blocks is repaired by the next apply that performs an update (for example a trivial change to `description`), not by an apply with an empty plan or by `-replace`, which recreates the policy.",
		Optional: true,
		Attributes: map[string]schema.Attribute{
			attrEvents: schema.SingleNestedAttribute{
				Description: "Linux event collection settings.",
				Optional:    true,
				Attributes: map[string]schema.Attribute{
					attrProcess: schema.BoolAttribute{
						Description: descCollectProcessEvents,
						Optional:    true,
					},
					attrNetwork: schema.BoolAttribute{
						Description: descCollectNetworkEvents,
						Optional:    true,
					},
					attrFile: schema.BoolAttribute{
						Description: descCollectFileEvents,
						Optional:    true,
					},
					attrSessionData: schema.BoolAttribute{
						Description: "Collect session data events.",
						Optional:    true,
					},
					attrTtyIO: schema.BoolAttribute{
						Description: "Collect TTY I/O events.",
						Optional:    true,
					},
					attrDNS: schema.BoolAttribute{
						Description: descCollectDNSEvents,
						Optional:    true,
					},
				},
			},
			attrMalware: schema.SingleNestedAttribute{
				Description: "Linux malware protection settings.",
				Optional:    true,
				Attributes: map[string]schema.Attribute{
					attrMode: schema.StringAttribute{
						Description: descMalwareMode,
						Optional:    true,
						Validators: []validator.String{
							stringvalidator.OneOf("off", "detect", "prevent"),
						},
					},
					attrBlocklist: schema.BoolAttribute{
						Description: descBlocklistEnabled,
						Optional:    true,
					},
					attrOnWriteScan: schema.BoolAttribute{
						Description: descOnWriteScan,
						Optional:    true,
					},
				},
			},
			attrMemoryProtection:   memoryProtectionSchema("Linux memory protection settings."),
			attrBehaviorProtection: behaviorProtectionSchema("Linux behavior protection settings."),
			attrPopup: schema.SingleNestedAttribute{
				Description: "Linux popup notification settings.",
				Optional:    true,
				Attributes: map[string]schema.Attribute{
					attrMalware:            popupItemSchema(),
					attrMemoryProtection:   popupItemSchema(),
					attrBehaviorProtection: popupItemSchema(),
				},
			},
			attrLogging: schema.SingleNestedAttribute{
				Description: "Linux logging settings.",
				Optional:    true,
				Attributes: map[string]schema.Attribute{
					attrFile: schema.StringAttribute{
						Description: descLoggingFileLevel,
						Optional:    true,
						Validators: []validator.String{
							stringvalidator.OneOf("info", "debug", "warning", "error", "critical"),
						},
					},
				},
			},
		},
	}
}
