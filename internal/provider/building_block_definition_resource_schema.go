package provider

import (
	"context"
	"fmt"
	"regexp"

	"github.com/hashicorp/terraform-plugin-framework-jsontypes/jsontypes"
	"github.com/hashicorp/terraform-plugin-framework-validators/mapvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/mapplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/objectdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/setdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/meshcloud/meshstack-cli/client"
	"github.com/meshcloud/meshstack-cli/client/types/enum"

	"github.com/meshcloud/terraform-provider-meshstack/internal/types/secret"
	"github.com/meshcloud/terraform-provider-meshstack/internal/validators"
)

// The widths meshStack stores these texts in.
const (
	maxLengthDefinitionDisplayName = 128
	maxLengthText                  = 255
	maxLengthCondition             = 512
	maxLengthValidationRegex       = 1000
)

// An attribute states its limit through this, so what a user reads cannot drift away from what the
// validator on the same attribute enforces.
func maxLengthNote(maxLength int) string {
	return fmt.Sprintf("At most %d characters.", maxLength)
}

func (r *buildingBlockDefinitionResource) Schema(ctx context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	// The policy descriptions below all hinge on dry-run support, which only the terraform implementation has.
	implementationTerraform := client.MeshBuildingBlockImplementationTypeTerraform

	versionAttributes := map[string]schema.Attribute{
		"uuid": schema.StringAttribute{
			MarkdownDescription: "UUID of the version.",
			Computed:            true,
		},
		"number": schema.Int64Attribute{
			MarkdownDescription: "Version number.",
			Computed:            true,
		},
		"state": schema.StringAttribute{
			MarkdownDescription: fmt.Sprintf("State of the version. One of %s.", client.MeshBuildingBlockDefinitionVersionStates.Markdown()),
			Computed:            true,
		},
		"content_hash": schema.StringAttribute{
			MarkdownDescription: "Content hash of the version. Will only change for draft versions when edited, otherwise constant.",
			Computed:            true,
		},
		"kind": schema.StringAttribute{
			MarkdownDescription: "meshObject type, always `" + client.MeshObjectKind.BuildingBlockDefinitionVersion + "`.",
			Computed:            true,
			Default:             stringdefault.StaticString(client.MeshObjectKind.BuildingBlockDefinitionVersion),
			PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			Validators:          []validator.String{stringvalidator.OneOf(client.MeshObjectKind.BuildingBlockDefinitionVersion)},
		},
		"workload_identity_federation": versionWifAttribute(
			"The identity a run of this version presents to a cloud: the `subject_template` of the runner in `version_spec.runner_ref`, " +
				"filled in by meshStack for this definition. Grant cloud access to `subject`. Null when the runner declares no workload identity federation. " +
				"`issuer` and the per-cloud `audience` belong to the runner, so a backplane created before any definition takes them as input. " +
				"A changed `subject_template` on the runner shows up on the next plan.",
		),
	}

	inputsAttribute := schema.MapNestedAttribute{
		MarkdownDescription: fmt.Sprintf("Map of input definitions for the building block. Keys are input names of at most %d characters, "+
			"values are input configuration objects. Inputs define parameters that building blocks can receive.", maxLengthText),
		Optional: true,
		Validators: []validator.Map{
			validators.BuildingBlockDefinitionTagInputs{},
			validators.BuildingBlockDefinitionPaymentMethodInputs{},
			mapvalidator.KeysAre(stringvalidator.LengthAtMost(maxLengthText)),
		},
		NestedObject: schema.NestedAttributeObject{
			Attributes: map[string]schema.Attribute{
				"display_name": schema.StringAttribute{
					MarkdownDescription: "Human-readable display name for the input. " + maxLengthNote(maxLengthText),
					Required:            true,
					Validators: []validator.String{
						stringvalidator.LengthAtMost(maxLengthText),
					},
				},
				"description": schema.StringAttribute{
					MarkdownDescription: "Description explaining the purpose and usage of the input. " + maxLengthNote(maxLengthText),
					Optional:            true,
					Validators: []validator.String{
						stringvalidator.LengthAtMost(maxLengthText),
					},
				},
				"type": schema.StringAttribute{
					MarkdownDescription: "Data type of the input. One of " + client.MeshBuildingBlockDefinitionInputTypes.Markdown() + ". " +
						client.MeshBuildingBlockIOTypeList.Markdown() + " is deprecated, use " + client.MeshBuildingBlockIOTypeCode.Markdown() + " instead. " +
						"Type " + client.MeshBuildingBlockIOTypeJson.Markdown() + " does not describe a single value: it gives the input a form of its own, " +
						"declared by `json_schema`, which meshPanel renders in place of one field.<br>" +
						"For type " + client.MeshBuildingBlockIOTypeFile.Markdown() + ", the value must be a MIME-typed base64 data blob. " +
						"Use `provider::meshstack::load_file` or `provider::meshstack::encode_file` to produce such a data blob. " +
						"When providing this value via `argument` or `default_value`, wrap the blob in `jsonencode(...)`, for example `argument = jsonencode(provider::meshstack::load_file(...))`.<br>" +
						"Must be " + client.MeshBuildingBlockIOTypeCode.Markdown() + " when `assignment_type` is " + client.MeshBuildingBlockInputAssignmentTypeTag.Markdown() +
						" (list of strings) or " + client.MeshBuildingBlockInputAssignmentTypePaymentMethod.Markdown() + " (object), as those assignment types send JSON-encoded values.",
					Required: true,
					Validators: []validator.String{
						stringvalidator.OneOf(client.MeshBuildingBlockDefinitionInputTypes.Strings()...),
					},
				},
				"assignment_type": schema.StringAttribute{
					MarkdownDescription: "How the input value is assigned. One of " + client.MeshBuildingBlockInputAssignmentTypes.Markdown() + ". " +
						"Also determines which additional attributes of an input are required or allowed.<br>" +
						enum.Of(
							client.MeshBuildingBlockInputAssignmentTypePlatformTenantID,
							client.MeshBuildingBlockInputAssignmentTypeMeshstackTenantUuid,
							client.MeshBuildingBlockInputAssignmentTypeProjectIdentifier,
							client.MeshBuildingBlockInputAssignmentTypeFullPlatformIdentifier,
							client.MeshBuildingBlockInputAssignmentTypeLandingZoneIdentifier,
						).Markdown() + " can only be declared on " + client.MeshBuildingBlockTypeTenantLevel.Markdown() + ", " +
						client.MeshBuildingBlockInputAssignmentTypePaymentMethod.Markdown() + " only on " + client.MeshBuildingBlockTypeWorkspaceLevel.Markdown() + ".<br>" +
						"The value of a " + client.MeshBuildingBlockInputAssignmentTypePaymentMethod.Markdown() + " input is the `ref` of one of the workspace's active Payment Methods, " +
						"for example `jsonencode(meshstack_payment_method.mypay.ref)`. The run receives the same `{\"kind\": \"meshPaymentMethod\", \"name\": \"<identifier>\"}`.<br>" +
						"The value of a " + client.MeshBuildingBlockInputAssignmentTypeLandingZoneIdentifier.Markdown() + " input is the identifier (`metadata.name`) of the landing zone of the tenant the building block lands in (since meshStack 2026.46.0).<br>" +
						"The value of a " + client.MeshBuildingBlockInputAssignmentTypeBuildingBlockUuid.Markdown() + " input is the UUID of the building block itself. " +
						client.MeshBuildingBlockInputAssignmentTypeTenantBuildingBlockUuid.Markdown() + " is deprecated, use " +
						client.MeshBuildingBlockInputAssignmentTypeBuildingBlockUuid.Markdown() + " instead (since meshStack 2026.48.0).",
					Required: true,
					Validators: []validator.String{
						stringvalidator.OneOf(client.MeshBuildingBlockInputAssignmentTypes.Strings()...),
					},
				},
				"argument": schema.StringAttribute{
					CustomType: jsontypes.NormalizedType{},
					MarkdownDescription: "Argument value for the input, depending on the assignment type. " +
						"**Required** if `assignment_type` is " + enum.Of(
						client.MeshBuildingBlockInputAssignmentTypeStatic,
						client.MeshBuildingBlockInputAssignmentTypeBuildingBlockOutput,
						client.MeshBuildingBlockInputAssignmentTypeTag,
					).Markdown() + ". " +
						"**Must not be provided** for other assignment types.<br>" +
						"For assignment type " + client.MeshBuildingBlockInputAssignmentTypeBuildingBlockOutput.Markdown() + ", the value must have the format `jsonencode(\"<BuildingBlockDefinitionUuid>.<outputName>\")`.<br>" +
						"For assignment type " + client.MeshBuildingBlockInputAssignmentTypeTag.Markdown() + ", the value names the tag to read and must have the format " +
						"`jsonencode(\"<target>.<tagKey>\")`, for example `jsonencode(\"WORKSPACE.costCenter\")`. The target is one of " +
						client.MeshBuildingBlockTagInputTargets.Markdown() + "; a `" + client.MeshBuildingBlockTypeWorkspaceLevel.String() + "` building block can only read " +
						client.MeshBuildingBlockTagInputTargetWorkspace.Markdown() + " tags. The tag must already exist in your tag schema; " +
						"prefer referencing a `meshstack_tag_definition` resource's `spec.key` over a literal key. " +
						"meshStack resolves the tag value per building block and passes it to the run as a JSON array of strings, or `null` when the tag holds no value.<br>" +
						"The value must be passed through `jsonencode()` to support dynamic typing as defined by the `type` attribute.<br>" +
						"For type " + client.MeshBuildingBlockIOTypeCode.Markdown() + ", the value must be an `jsonencode`'d string, e.g. `jsonencode(\"some code\")` and the interpretation of the `\"some code\"` string is implementation-specific.<br>" +
						"For the `terraform` implementation, the " + client.MeshBuildingBlockIOTypeCode.Markdown() + " input value should be `jsonencode`'d again, as any JSON is a valid HCL expression, which is properly passed to a variable input by the runner.<br>" +
						"For example, if the variable input specifies `type = map(string)`, then a type-matching value input is `jsonencode(jsonencode({some-key: \"some-value\"}))`.",
					Optional: true,
				},
				"default_value": schema.StringAttribute{
					CustomType: jsontypes.NormalizedType{},
					MarkdownDescription: "Default value for the input. " +
						"**Can only be provided** if `assignment_type` is " + enum.Of(
						client.MeshBuildingBlockInputAssignmentTypeUserInput,
						client.MeshBuildingBlockInputAssignmentTypePlatformOperatorManualInput,
					).Markdown() + ". " +
						"Must be passed through `jsonencode()` to match the `type` attribute.",
					Optional: true,
				},
				"sensitive": schema.SingleNestedAttribute{
					MarkdownDescription: "Configuration for sensitive input values. " +
						"**Mutually exclusive** with the non-sensitive `argument` and `default_value` attributes. " +
						"When an input is marked as sensitive, use the nested `sensitive.argument` or `sensitive.default_value` instead of the top-level attributes. " +
						"You can provide an empty attribute `sensitive = {}` to mark this input as sensitive without providing values. " +
						"Sensitive inputs are **only supported** for `assignment_type` of " + enum.Of(
						client.MeshBuildingBlockInputAssignmentTypeUserInput,
						client.MeshBuildingBlockInputAssignmentTypePlatformOperatorManualInput,
						client.MeshBuildingBlockInputAssignmentTypeStatic).Markdown() + ".",
					Optional: true,
					Attributes: map[string]schema.Attribute{
						"argument": secret.ResourceSchema(secret.ResourceSchemaOptions{
							MarkdownDescription: "Sensitive variant of the `argument` attribute. Contains encrypted secret data.",
							Optional:            true,
						}),
						"default_value": secret.ResourceSchema(secret.ResourceSchemaOptions{
							MarkdownDescription: "Sensitive variant of the `default_value` attribute. Contains encrypted secret data.",
							Optional:            true,
						}),
					},
				},
				"is_environment": schema.BoolAttribute{
					MarkdownDescription: "Whether this input is exposed as an environment variable (when `true`) or as a regular variable (when `false`).",
					Optional:            true,
					Computed:            true,
					Default:             booldefault.StaticBool(false),
				},
				"updateable_by_consumer": schema.BoolAttribute{
					MarkdownDescription: "Whether the input value can be updated by consumers without admin or platform operator permissions.<br>" +
						"Note for " + client.MeshBuildingBlockInputAssignmentTypePaymentMethod.Markdown() + " input: Only an admin can change the Payment Method " +
						"after ordering the building block if this flag is `false`. " +
						"Existing BBDs must use `true` here when adding a " + client.MeshBuildingBlockInputAssignmentTypePaymentMethod.Markdown() + " input in later versions.",
					Optional: true,
					Computed: true,
					Default:  booldefault.StaticBool(false),
				},
				"is_optional": schema.BoolAttribute{
					MarkdownDescription: "Whether the input may be left unset when a building block is filled in. " +
						"meshStack then sends no value and your implementation falls back to the default declared in its own code, " +
						"e.g. the OpenTofu variable's `default` or the GitHub workflow input's `default`. " +
						"For " + client.MeshBuildingBlockInputAssignmentTypeTag.Markdown() + " it means the tag may hold no value, " +
						"so the building block runs without it instead of waiting for the tag to be set. " +
						"**Only supported** for `assignment_type` " + optionalInputAssignmentTypes.Markdown() +
						", and **not** for type " + client.MeshBuildingBlockIOTypeBoolean.Markdown() +
						" or for the `manual` implementation. " +
						"**Mutually exclusive** with `default_value` and `sensitive.default_value`, which would defeat the purpose. " +
						"Requires meshStack 2026.36.0 or later, and 2026.38.0 or later for " +
						client.MeshBuildingBlockInputAssignmentTypeTag.Markdown() + ".",
					Optional: true,
					Computed: true,
					Default:  booldefault.StaticBool(false),
				},
				"selectable_values": schema.SetAttribute{
					MarkdownDescription: "Set of allowed values for the input. **Required** to be non-empty when `type` is " + client.MeshBuildingBlockIOTypeSingleSelect.Markdown() + " or " + client.MeshBuildingBlockIOTypeMultiSelect.Markdown() + ".",
					ElementType:         types.StringType,
					Optional:            true,
					Validators: []validator.Set{
						setvalidator.NoNullValues(),
						setvalidator.SizeAtLeast(1),
					},
				},
				"value_validation_regex": schema.StringAttribute{
					MarkdownDescription: "Regular expression pattern to validate input values. " + maxLengthNote(maxLengthValidationRegex),
					Optional:            true,
					Validators: []validator.String{
						stringvalidator.LengthAtMost(maxLengthValidationRegex),
					},
				},
				"validation_regex_error_message": schema.StringAttribute{
					MarkdownDescription: "Error message to display when regex validation fails. " + maxLengthNote(maxLengthText),
					Optional:            true,
					Validators: []validator.String{
						stringvalidator.LengthAtMost(maxLengthText),
					},
				},
				"json_schema": schema.StringAttribute{
					CustomType: jsontypes.NormalizedType{},
					MarkdownDescription: "The form this input is filled in through, as a `jsonencode`'d JSON Schema. " +
						"**Required** when `type` is " + client.MeshBuildingBlockIOTypeJson.Markdown() + ", " +
						"and **must not be provided** for any other type.<br>" +
						"meshPanel renders the form from it, so a consumer fills in its fields rather than a single value. " +
						"What the form produces reaches the building block as JSON text, exactly like a " +
						client.MeshBuildingBlockIOTypeCode.Markdown() + " input, so an OpenTofu module needs nothing beyond a matching variable type. " +
						"meshStack checks every value against the schema when it is set, through meshPanel and the API alike, " +
						"and rejects one the schema does not allow.",
					Optional: true,
				},
				"condition": schema.StringAttribute{
					MarkdownDescription: "[CEL](https://cel.dev) expression deciding whether this input applies, for example `input.cloud_provider == \"aws\"`. " +
						"Other inputs of the same version are read with an `input.` prefix. " +
						"While the condition does not hold, meshPanel hides the input and meshStack sends no value for it, " +
						"so your implementation falls back to the default declared in its own code, exactly as for `is_optional`.<br>" +
						"**Only supported** for `assignment_type` " + enum.Of(
						client.MeshBuildingBlockInputAssignmentTypeUserInput,
						client.MeshBuildingBlockInputAssignmentTypePlatformOperatorManualInput,
					).Markdown() + ", and **not** for the `manual` implementation. " +
						"The condition of a " + client.MeshBuildingBlockInputAssignmentTypeUserInput.Markdown() + " may read other " + client.MeshBuildingBlockInputAssignmentTypeUserInput.Markdown() + " inputs. " +
						"The condition of a " + client.MeshBuildingBlockInputAssignmentTypePlatformOperatorManualInput.Markdown() + " may read both, because the operator fills theirs in once the user's answers are already there. " +
						"Both may read a " + client.MeshBuildingBlockInputAssignmentTypeLandingZoneIdentifier.Markdown() + " input, because the tenant brings its landing zone along; this needs meshStack 2026.47.0 or later. " +
						"A referenced input must not be sensitive or of type " + client.MeshBuildingBlockIOTypeList.Markdown() + ", and its key must contain no `-`. " +
						"Conditions must not read each other in a cycle. " +
						"Only a subset of CEL is accepted (comparisons, `&&`/`||`/`!`, `in`, `startsWith`/`endsWith`/`contains`/`size`, whole-number arithmetic); " +
						"see the meshStack documentation on conditional inputs. " +
						maxLengthNote(maxLengthCondition) + " Requires meshStack 2026.37.0 or later.",
					Optional: true,
					Validators: []validator.String{
						stringvalidator.LengthAtMost(maxLengthCondition),
						stringvalidator.RegexMatches(regexp.MustCompile(`\S`), "must not be blank"),
					},
				},
				"display_order": schema.Int64Attribute{
					MarkdownDescription: "Numeric value controlling in which order the inputs are displayed in the UI. " +
						"Cannot be changed on a released version. When omitted, uses the existing value from state, if any. " +
						"Otherwise the backend assigns one (`0` for a newly declared input).",
					Optional: true,
					Computed: true,
					PlanModifiers: []planmodifier.Int64{
						int64planmodifier.UseNonNullStateForUnknown(),
					},
				},
			},
		},
	}

	outputs := schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{
		"display_name": schema.StringAttribute{
			MarkdownDescription: "Human-readable display name for the output. " +
				"For manual building blocks this is optional; when omitted it is derived from the matching input's display name. " +
				maxLengthNote(maxLengthText),
			Optional: true,
			Computed: true,
			PlanModifiers: []planmodifier.String{
				stringplanmodifier.UseNonNullStateForUnknown(),
			},
			Validators: []validator.String{
				stringvalidator.LengthAtMost(maxLengthText),
			},
		},
		"assignment_type": schema.StringAttribute{
			MarkdownDescription: fmt.Sprintf("How the output is used. One of %s. Defaults to %s.",
				client.MeshBuildingBlockDefinitionOutputAssignmentTypes.Markdown(),
				client.MeshBuildingBlockDefinitionOutputAssignmentTypeNone.Markdown(),
			),
			Optional: true,
			Computed: true,
			Default:  stringdefault.StaticString(client.MeshBuildingBlockDefinitionOutputAssignmentTypeNone.String()),
			Validators: []validator.String{
				stringvalidator.OneOf(client.MeshBuildingBlockDefinitionOutputAssignmentTypes.Strings()...),
			},
		},
		"type": schema.StringAttribute{
			MarkdownDescription: "Data type of the output. One of " + client.MeshBuildingBlockOutputIOTypes.Markdown() + ". " +
				"For manual building blocks the type is always derived from the matching input and must not be set.",
			Optional: true,
			Computed: true,
			Validators: []validator.String{
				stringvalidator.OneOf(client.MeshBuildingBlockOutputIOTypes.Strings()...),
			},
			PlanModifiers: []planmodifier.String{
				stringplanmodifier.UseNonNullStateForUnknown(),
			},
		},
		"display_order": schema.Int64Attribute{
			MarkdownDescription: "Numeric value controlling in which order the outputs are displayed in the UI. " +
				"Cannot be changed on a released version. When omitted, the value is derived from the backend (for manual " +
				"building blocks: the input's position) and then held stable from state.",
			Optional: true,
			Computed: true,
			PlanModifiers: []planmodifier.Int64{
				int64planmodifier.UseNonNullStateForUnknown(),
			},
		},
	},
	}

	approvalGate := func(description string) schema.BoolAttribute {
		return schema.BoolAttribute{
			MarkdownDescription: description,
			Optional:            true,
			Computed:            true,
			Default:             booldefault.StaticBool(false),
		}
	}
	approvalPoliciesAttributes := map[string]schema.Attribute{
		"version_upgrade":         approvalGate("Whether upgrading a building block to a newer definition version requires approval."),
		"user_input_changes":      approvalGate("Whether changes to user-provided inputs require approval."),
		"manual_triggers":         approvalGate("Whether a manually triggered run requires approval."),
		"building_block_creation": approvalGate("Whether creating a new building block from this definition requires approval."),
		"any_input_changes":       approvalGate("Whether any input change - user-provided or system-generated - requires approval."),
	}
	approvalPoliciesAttribute := schema.SingleNestedAttribute{
		MarkdownDescription: "Which run triggers require an operator's approval before the run is applied. " +
			"An approver reviews the planned changes of a dry run, so enabling any approval gate requires the " +
			implementationTerraform.Markdown() + " implementation. Every other implementation has no dry run, and such a " +
			"configuration is rejected at plan time. Defaults to no approval gate at all.",
		Optional:   true,
		Computed:   true,
		Default:    objectdefault.StaticValue(attributeDefaultsObject(ctx, approvalPoliciesAttributes)),
		Attributes: approvalPoliciesAttributes,
		Validators: []validator.Object{
			validators.BuildingBlockDefinitionApprovals{},
		},
	}

	scheduleAttributes := map[string]schema.Attribute{
		"mode": schema.StringAttribute{
			MarkdownDescription: fmt.Sprintf(
				"What runs on the schedule. One of %s. %s only reports drift, %s also fixes it. "+
					"%s requires the %s implementation; %s works with every implementation except %s.",
				client.MeshBuildingBlockScheduleModes.Markdown(),
				client.MeshBuildingBlockScheduleModeDriftDetection.Markdown(),
				client.MeshBuildingBlockScheduleModeDriftReconciliation.Markdown(),
				client.MeshBuildingBlockScheduleModeDriftDetection.Markdown(),
				implementationTerraform.Markdown(),
				client.MeshBuildingBlockScheduleModeDriftReconciliation.Markdown(),
				client.MeshBuildingBlockImplementationTypeManual.Markdown(),
			),
			Optional: true,
			Computed: true,
			Default:  stringdefault.StaticString(client.MeshBuildingBlockScheduleModeDisabled.String()),
			Validators: []validator.String{
				stringvalidator.OneOf(client.MeshBuildingBlockScheduleModes.Strings()...),
			},
		},
		"frequency": schema.StringAttribute{
			MarkdownDescription: fmt.Sprintf(
				"How often the schedule runs. One of %s. Must be %s when `mode` is %s, and must not be %s otherwise.",
				client.MeshBuildingBlockScheduleFrequencies.Markdown(),
				client.MeshBuildingBlockScheduleFrequencyNone.Markdown(),
				client.MeshBuildingBlockScheduleModeDisabled.Markdown(),
				client.MeshBuildingBlockScheduleFrequencyNone.Markdown(),
			),
			Optional: true,
			Computed: true,
			Default:  stringdefault.StaticString(client.MeshBuildingBlockScheduleFrequencyNone.String()),
			Validators: []validator.String{
				stringvalidator.OneOf(client.MeshBuildingBlockScheduleFrequencies.Strings()...),
			},
		},
		"automatic_approval": schema.BoolAttribute{
			MarkdownDescription: fmt.Sprintf(
				"Whether meshStack fixes drift without an operator's approval. Can only be `true` when `mode` is %s, "+
					"and is required there for every implementation except %s, which is the only one that can produce the dry run an approver reviews.",
				client.MeshBuildingBlockScheduleModeDriftReconciliation.Markdown(),
				implementationTerraform.Markdown(),
			),
			Optional: true,
			Computed: true,
			Default:  booldefault.StaticBool(false),
		},
	}
	scheduleAttribute := schema.SingleNestedAttribute{
		MarkdownDescription: "Drift detection and drift reconciliation schedule for the building blocks of this definition. " +
			"Defaults to no schedule.",
		Optional:   true,
		Computed:   true,
		Default:    objectdefault.StaticValue(attributeDefaultsObject(ctx, scheduleAttributes)),
		Attributes: scheduleAttributes,
		Validators: []validator.Object{
			validators.BuildingBlockDefinitionSchedule{},
		},
	}

	dependencyRef := meshRefByUuid(meshRefOptions{Kind: client.MeshObjectKind.BuildingBlockDefinition, InSet: true})
	dependencyRefs := schema.NestedAttributeObject{
		Attributes: dependencyRef.Attributes,
		Validators: dependencyRef.Validators,
	}

	resp.Schema = schema.Schema{
		Version: 1,
		MarkdownDescription: "Manages a meshBuildingBlockDefinition in meshStack. " +
			"Building Block Definitions define reusable automation components that can be executed on workspaces or tenants. " +
			"This resource combines the building block definition metadata with version information in a single resource for simplified management." +
			agentContextNote(),

		Attributes: map[string]schema.Attribute{
			"metadata": schema.SingleNestedAttribute{
				MarkdownDescription: "Metadata of the building block definition. Contains identifiers and ownership details.",
				Required:            true,
				Attributes: map[string]schema.Attribute{
					"uuid": schema.StringAttribute{
						MarkdownDescription: "UUID to uniquely identify the building block definition.",
						Computed:            true,
						PlanModifiers: []planmodifier.String{
							stringplanmodifier.UseStateForUnknown(),
						},
					},
					"owned_by_workspace": requiredReplaceOnChangeString("Identifier of the workspace that owns this building block definition."),
					"tags":               tagsAttribute(tagsOptions{Kind: client.MeshObjectKind.BuildingBlockDefinition, Restricted: true}),
				},
			},

			"spec": schema.SingleNestedAttribute{
				MarkdownDescription: "Specification of the building block definition. Contains configuration settings for the building block.",
				Required:            true,
				Attributes: map[string]schema.Attribute{
					"display_name": schema.StringAttribute{
						MarkdownDescription: "Display name of the building block definition as shown in meshPanel. " + maxLengthNote(maxLengthDefinitionDisplayName),
						Required:            true,
						Validators: []validator.String{
							stringvalidator.LengthAtMost(maxLengthDefinitionDisplayName),
						},
					},
					"display_name_template": schema.StringAttribute{
						MarkdownDescription: "Mustache-like template that names every new building block of this definition after " +
							"the values it was ordered with, for example `Project {{projectName}}`. A placeholder must name an " +
							"input of the definition and nothing else; if any placeholder cannot be resolved, the building block " +
							"is named after the unrendered template instead. Without this attribute, a new building block is " +
							"named after `display_name`. Needs a meshStack that serves the field: an older one leaves it out of " +
							"its response, so an apply that sets it fails OpenTofu's consistency check. " +
							maxLengthNote(maxLengthText),
						Optional: true,
						Validators: []validator.String{
							stringvalidator.LengthAtMost(maxLengthText),
						},
					},
					"symbol": schema.StringAttribute{
						MarkdownDescription: "Symbol/icon of the building block definition as shown in meshPanel. " +
							"This can either be an URL starting with `http[s]://` or a base64 encoded data blob. " +
							"The function `provider::meshstack::load_image_file(<filepath>)` produces such a data blob from a local file.",
						Optional: true,
						Computed: true,
						PlanModifiers: []planmodifier.String{
							stringplanmodifier.UseStateForUnknown(),
						},
						Validators: []validator.String{
							validators.SymbolSize{},
						},
					},
					"description": schema.StringAttribute{
						MarkdownDescription: "Description of the building block definition as shown in meshPanel. " + maxLengthNote(maxLengthText),
						Required:            true,
						Validators: []validator.String{
							stringvalidator.LengthAtMost(maxLengthText),
						},
					},
					"readme": schema.StringAttribute{
						MarkdownDescription: "Detailed readme/documentation in markdown format.",
						Optional:            true,
					},
					"support_url": schema.StringAttribute{
						MarkdownDescription: "URL pointing to support resources for the building block definition. " + maxLengthNote(maxLengthText),
						Optional:            true,
						Validators: []validator.String{
							stringvalidator.LengthAtMost(maxLengthText),
						},
					},
					"documentation_url": schema.StringAttribute{
						MarkdownDescription: "URL pointing to documentation for the building block definition. " + maxLengthNote(maxLengthText),
						Optional:            true,
						Validators: []validator.String{
							stringvalidator.LengthAtMost(maxLengthText),
						},
					},
					"supported_platforms": schema.SetNestedAttribute{
						MarkdownDescription: fmt.Sprintf("Set of platforms that this building block supports, each of them a whole platform type, one individual platform or one landing zone. An individual platform or a landing zone is best written as its own `ref`, for example `meshstack_platform.my_azure.ref` or `meshstack_landingzone.dev.ref`. Required and must be non-empty if target_type is `%s`.", client.MeshBuildingBlockTypeTenantLevel),
						Optional:            true,
						Validators: []validator.Set{
							validators.SupportedPlatforms{},
						},
						NestedObject: schema.NestedAttributeObject{
							Validators: []validator.Object{
								validators.DiscriminatedAttributesValidator{
									Discriminator: "kind",
									RequiredFor: map[string]string{
										client.MeshObjectKind.PlatformType: "name",
										client.MeshObjectKind.Platform:     "uuid",
										client.MeshObjectKind.LandingZone:  "name",
									},
								},
							},
							Attributes: map[string]schema.Attribute{
								"kind": schema.StringAttribute{
									MarkdownDescription: "Kind of the platform ref, one of `" + client.MeshObjectKind.PlatformType + "`, `" + client.MeshObjectKind.Platform + "` and `" + client.MeshObjectKind.LandingZone + "`. An entry with a platform type supports every platform of that type, and an entry with a platform supports every landing zone of that platform, also the ones added later. So narrow a definition by using individual platforms or landing zones instead of the type or platform rather than next to it. Using an individual platform requires meshStack 2026.40.0 or later, using a landing zone requires meshStack 2026.46.0 or later.",
									Optional:            true,
									Computed:            true,
									Default:             stringdefault.StaticString(client.MeshObjectKind.PlatformType),
									Validators: []validator.String{
										stringvalidator.OneOf(client.MeshObjectKind.PlatformType, client.MeshObjectKind.Platform, client.MeshObjectKind.LandingZone),
									},
								},
								"name": schema.StringAttribute{
									MarkdownDescription: "Identifier (`metadata.name`) of the platform type, for example `AZURE`, or of the landing zone. Required when `kind = \"" + client.MeshObjectKind.PlatformType + "\"` or `kind = \"" + client.MeshObjectKind.LandingZone + "\"`, must be omitted for `kind = \"" + client.MeshObjectKind.Platform + "\"`.",
									Optional:            true,
									Validators: []validator.String{
										stringvalidator.ExactlyOneOf(
											path.MatchRelative().AtParent().AtName("name"),
											path.MatchRelative().AtParent().AtName("uuid"),
										),
									},
								},
								"uuid": schema.StringAttribute{
									MarkdownDescription: "UUID (`metadata.uuid`) of the platform. Required when `kind = \"" + client.MeshObjectKind.Platform + "\"`, must be omitted for `kind = \"" + client.MeshObjectKind.PlatformType + "\"` and `kind = \"" + client.MeshObjectKind.LandingZone + "\"`. Assigning the platform's whole `ref` sets this and `kind` together.",
									Optional:            true,
								},
							},
						},
					},
					"run_transparency": schema.BoolAttribute{
						MarkdownDescription: "Specifies the building block run control. When set to `true`, both platform teams and workspace users can view detailed run logs and re-run building blocks. When set to `false` (default), only platform teams have this access.",
						Optional:            true,
						Computed:            true,
						Default:             booldefault.StaticBool(false),
					},
					"approval_policies": approvalPoliciesAttribute,
					"schedule":          scheduleAttribute,
					"use_in_landing_zones_only": schema.BoolAttribute{
						MarkdownDescription: "Whether this building block definition is for use in platform team automation only. Such a definition is hidden from the marketplace. " +
							"Only a landing zone, as a mandatory or recommended building block, or a building block run, as a composition building block using the run's ephemeral API key, can add a building block of it.",
						Optional: true,
						Computed: true,
						Default:  booldefault.StaticBool(false),
					},
					"target_type": schema.StringAttribute{
						MarkdownDescription: fmt.Sprintf("Type of building block definition. Determines where building blocks can be attached. Cannot be changed after initial creation. One of %s.", client.MeshBuildingBlockTypes.Markdown()),
						Optional:            true,
						Computed:            true,
						Default:             stringdefault.StaticString(client.MeshBuildingBlockTypeWorkspaceLevel.String()),
						Validators: []validator.String{
							stringvalidator.OneOf(client.MeshBuildingBlockTypes.Strings()...),
						},
						PlanModifiers: []planmodifier.String{
							stringplanmodifier.RequiresReplace(),
						},
					},
					"notification_subscribers": schema.SetAttribute{
						MarkdownDescription: "Set of subscribers to notify about events related to this building block. Prefix usernames with `user:` and emails with `email:`.",
						ElementType:         types.StringType,
						Optional:            true,
						Computed:            true,
						Validators: []validator.Set{
							setvalidator.ValueStringsAre(stringvalidator.RegexMatches(regexp.MustCompile(`^(user:|email:)\S`), "Entries must start with user: or email:")),
						},
						Default: setdefault.StaticValue(types.SetValueMust(types.StringType, nil)),
					},
				},
			},

			"version_spec": schema.SingleNestedAttribute{
				MarkdownDescription: "Version specification for the building block definition.",
				Required:            true,
				Attributes: map[string]schema.Attribute{
					"draft": schema.BoolAttribute{
						MarkdownDescription: "Whether the current version is a draft. Set to false to release the version. " +
							"Release it in an apply that does not change its content: apply a change with `true` first, " +
							"then set `false` in a later apply.",
						Required: true,
					},
					"state": schema.StringAttribute{
						MarkdownDescription: "State of the current version. One of " + client.MeshBuildingBlockDefinitionVersionStates.Markdown() + ".",
						Computed:            true,
						Validators: []validator.String{
							stringvalidator.OneOf(client.MeshBuildingBlockDefinitionVersionStates.Strings()...),
						},
						PlanModifiers: []planmodifier.String{
							stringplanmodifier.UseStateForUnknown(),
						},
					},
					"version_number": schema.Int64Attribute{
						MarkdownDescription: "The current version number, see also dedicated `version_latest` and `version_latest_release` outputs.",
						Computed:            true,
						PlanModifiers: []planmodifier.Int64{
							int64planmodifier.UseStateForUnknown(),
						},
					},
					"runner_ref": meshRefByUuid(meshRefOptions{Kind: client.MeshObjectKind.BuildingBlockRunner, Description: "Reference to the runner. " +
						"If omitted, the provider assigns meshStack's default runner to a draft.", OptionalComputed: true}),
					"only_apply_once_per_tenant": schema.BoolAttribute{
						MarkdownDescription: "Whether this building block can only be applied once per tenant.",
						Optional:            true,
						Computed:            true,
						Default:             booldefault.StaticBool(false),
						PlanModifiers: []planmodifier.Bool{
							boolplanmodifier.RequiresReplace(),
						},
					},
					"deletion_mode": schema.StringAttribute{
						MarkdownDescription: fmt.Sprintf("Deletion behavior. One of %s.", client.BuildingBlockDeletionModes.Markdown()),
						Optional:            true,
						Computed:            true,
						Default:             stringdefault.StaticString(client.BuildingBlockDeletionModeDelete.String()),
						Validators: []validator.String{
							stringvalidator.OneOf(client.BuildingBlockDeletionModes.Strings()...),
						},
					},
					"permissions": schema.SetAttribute{
						MarkdownDescription: "Set of API permissions required by this building block. " +
							"Will provide building block runs with an ephemeral API token with the specified workspace permissions. " +
							"See [Workspace Permissions](https://docs.meshcloud.io/api/authentication/api-permissions/) for available values and " +
							"[documentation on ephemeral API keys](https://docs.dev.meshcloud.io/concepts/building-block/#ephemeral-api-keys).",
						Optional:    true,
						Computed:    true,
						ElementType: types.StringType,
						Default:     setdefault.StaticValue(types.SetValueMust(types.StringType, nil)),
						Validators: []validator.Set{
							setvalidator.ValueStringsAre(
								workspaceApiPermissionValidator(),
							),
						},
					},
					"dependency_refs": schema.SetNestedAttribute{
						MarkdownDescription: "Set of refs to building block definitions this definition depends on. " +
							"Prefer reusable refs from `meshstack_building_block_definition.<name>.ref` or " +
							"`one(data.meshstack_building_block_definitions.<name>.building_block_definitions).ref`.",
						Optional:     true,
						Computed:     true,
						Default:      emptySetDefault(dependencyRefs),
						NestedObject: dependencyRefs,
					},
					"inputs": inputsAttribute,
					"outputs": schema.MapNestedAttribute{
						MarkdownDescription: fmt.Sprintf("Map of output definitions for the building block. Keys are output names of at most %d characters, ", maxLengthText) +
							"values are output configuration objects. " +
							"Outputs define values that building blocks produce and can be consumed by other building blocks. " +
							"If implementation type is " + client.MeshBuildingBlockImplementationTypeManual.Markdown() +
							", outputs are derived from the inputs by the backend (one output per input) and this attribute is a " +
							"**sparse override**: declare only the outputs you want to customize (keyed by the matching input); the rest are derived. " +
							"An empty map or omitting it entirely means \"no overrides\". A declared output's `display_name`, `display_order`, and " +
							"`assignment_type` (any of " + client.MeshBuildingBlockDefinitionOutputAssignmentTypes.Markdown() + ") are honored; " +
							"its `type` is always derived from the input's translated output type (`SINGLE_SELECT` becomes `STRING`, `MULTI_SELECT`/`LIST` become `CODE`) and must not be set.",
						Optional:     true,
						Computed:     true,
						NestedObject: outputs,
						Validators: []validator.Map{
							mapvalidator.KeysAre(stringvalidator.LengthAtMost(maxLengthText)),
						},
						PlanModifiers: []planmodifier.Map{
							mapplanmodifier.UseStateForUnknown(),
						},
					},

					"implementation": schema.SingleNestedAttribute{
						MarkdownDescription: "Implementation configuration for the building block. Must contain exactly one of `manual`, `terraform`, `github_workflows`, `gitlab_pipeline`, or `azure_devops_pipeline`.",
						Required:            true,
						Validators: []validator.Object{
							validators.ExactlyOneAttributeValidator{},
						},
						Attributes: map[string]schema.Attribute{
							"manual": schema.SingleNestedAttribute{
								MarkdownDescription: "Manual implementation (no automation).",
								Optional:            true,
								Attributes:          map[string]schema.Attribute{},
							},
							"terraform": schema.SingleNestedAttribute{
								MarkdownDescription: "OpenTofu implementation configuration.",
								Optional:            true,
								Attributes: map[string]schema.Attribute{
									"terraform_version": schema.StringAttribute{
										MarkdownDescription: "OpenTofu version such as `1.9.0`, or a version constraint such as `~> 1.12`. " +
											"The runner uses its own OpenTofu version when that satisfies the constraint, and otherwise downloads the newest OpenTofu release that does. " +
											"A runner that predates constraint support accepts an exact version only.",
										Required: true,
									},
									"repository_url": schema.StringAttribute{
										MarkdownDescription: "Git repository URL containing the OpenTofu code.",
										Required:            true,
									},
									"async": schema.BoolAttribute{
										MarkdownDescription: "Asynchronous OpenTofu is an advanced option for custom runners and workarounds. " +
											"Prefer synchronous runs. For an asynchronous pipeline, use a GitHub workflow, Azure DevOps pipeline " +
											"or GitLab pipeline implementation.",
										Optional: true,
										Computed: true,
										Default:  booldefault.StaticBool(false),
									},
									"repository_path": schema.StringAttribute{
										MarkdownDescription: "Path within the repository to the OpenTofu module.",
										Optional:            true,
									},
									"ref_name": schema.StringAttribute{
										MarkdownDescription: "Git reference (branch, tag, or commit) to use.",
										Optional:            true,
									},
									"ssh_private_key": secret.ResourceSchema(secret.ResourceSchemaOptions{
										MarkdownDescription: "SSH private key for accessing private repositories.",
										Optional:            true,
									}),
									"use_mesh_http_backend_fallback": schema.BoolAttribute{
										MarkdownDescription: "Whether to use meshStack's HTTP backend as fallback. Defaults to `true` as using a persisted state is recommended.",
										Optional:            true,
										Computed:            true,
										Default:             booldefault.StaticBool(true),
									},
									"enforce_lock_file": schema.BoolAttribute{
										MarkdownDescription: "Requires a committed `.terraform.lock.hcl` in the module folder, generated with OpenTofu. " +
											"The runner runs `tofu init` without `-upgrade` and fails the run when the lock file is missing or " +
											"when a provider or its version differs from it. When `false`, the runner runs `tofu init -upgrade` " +
											"and ignores a lock file. A runner without support for this option ignores it. " +
											"Defaults to `true` for a new OpenTofu implementation. When omitted, an existing definition keeps its value.",
										Optional:      true,
										Computed:      true,
										PlanModifiers: []planmodifier.Bool{enforceLockFileModifier{}},
									},
									"ssh_known_host": schema.SingleNestedAttribute{
										MarkdownDescription: "SSH known host configuration.",
										Optional:            true,
										Attributes: map[string]schema.Attribute{
											"host": schema.StringAttribute{
												MarkdownDescription: "Hostname (e.g., `github.com`).",
												Required:            true,
											},
											"key_type": schema.StringAttribute{
												MarkdownDescription: "SSH key type (e.g., `ssh-rsa`).",
												Required:            true,
											},
											"key_value": schema.StringAttribute{
												MarkdownDescription: "SSH key value.",
												Required:            true,
											},
										},
									},
									"pre_run_script": schema.StringAttribute{
										MarkdownDescription: "Shell script executed after `tofu init` and before `tofu apply`/`tofu destroy` in the runner container. ",
										Optional:            true,
									},
								},
							},

							"github_workflows": schema.SingleNestedAttribute{
								MarkdownDescription: "GitHub Workflows implementation configuration.",
								Optional:            true,
								Attributes: map[string]schema.Attribute{
									"repository": schema.StringAttribute{
										MarkdownDescription: "Name of the GitHub repository, without the owner. The owner comes from the integration.",
										Required:            true,
									},
									"branch": schema.StringAttribute{
										MarkdownDescription: "Branch to use for workflows.",
										Required:            true,
									},
									"apply_workflow": schema.StringAttribute{
										MarkdownDescription: "Workflow file name for apply operations.",
										Required:            true,
									},
									"destroy_workflow": schema.StringAttribute{
										MarkdownDescription: "Workflow file name for destroy operations.",
										Optional:            true,
									},
									"async": schema.BoolAttribute{
										MarkdownDescription: "Whether to run workflows asynchronously.",
										Optional:            true,
										Computed:            true,
										Default:             booldefault.StaticBool(false),
									},
									"omit_run_object_input": schema.BoolAttribute{
										MarkdownDescription: "Whether to omit run object input.",
										Optional:            true,
										Computed:            true,
										Default:             booldefault.StaticBool(false),
									},
									"integration_ref": meshRefByUuid(meshRefOptions{Kind: client.MeshObjectKind.Integration, Description: "Reference to the integration to use."}),
								},
							},
							"gitlab_pipeline": schema.SingleNestedAttribute{
								MarkdownDescription: "GitLab Pipeline implementation configuration.",
								Optional:            true,
								Attributes: map[string]schema.Attribute{
									"project_id": schema.StringAttribute{
										MarkdownDescription: "GitLab project ID.",
										Required:            true,
									},
									"ref_name": schema.StringAttribute{
										MarkdownDescription: "Git reference (branch, tag) to use.",
										Required:            true,
									},
									"pipeline_trigger_token": secret.ResourceSchema(secret.ResourceSchemaOptions{
										MarkdownDescription: "GitLab pipeline trigger token.",
									}),
									"integration_ref": meshRefByUuid(meshRefOptions{Kind: client.MeshObjectKind.Integration, Description: "Reference to the integration to use."}),
								},
							},
							"azure_devops_pipeline": schema.SingleNestedAttribute{
								MarkdownDescription: "Azure DevOps Pipeline implementation configuration.",
								Optional:            true,
								Attributes: map[string]schema.Attribute{
									"project": schema.StringAttribute{
										MarkdownDescription: "Azure DevOps project name.",
										Required:            true,
									},
									"pipeline_id": schema.StringAttribute{
										MarkdownDescription: "Azure DevOps pipeline ID.",
										Required:            true,
									},
									"ref_name": schema.StringAttribute{
										MarkdownDescription: "The Git reference name (branch, tag, or commit) to use for the Azure DevOps pipeline run. Example: `refs/heads/my-branch`.",
										Optional:            true,
									},
									"async": schema.BoolAttribute{
										MarkdownDescription: "Whether to run pipeline asynchronously.",
										Optional:            true,
										Computed:            true,
										Default:             booldefault.StaticBool(false),
									},
									"integration_ref": meshRefByUuid(meshRefOptions{Kind: client.MeshObjectKind.Integration, Description: "Reference to the integration to use"}),
								},
							},
						},
					},
				},
			},

			"version_latest": schema.SingleNestedAttribute{
				MarkdownDescription: "Latest version (including drafts). Useful for wiring `meshstack_building_block.spec.building_block_definition_version_ref`.",
				Computed:            true,
				Attributes:          versionAttributes,
			},
			"version_latest_release": schema.SingleNestedAttribute{
				MarkdownDescription: "Latest released version (excludes drafts). Null if no released version exists yet.",
				Computed:            true,
				Optional:            true,
				Attributes:          versionAttributes,
			},
			"versions": schema.MapNestedAttribute{
				MarkdownDescription: "All versions of this building block definition. Never empty. " + versionsKeyDescription,
				Computed:            true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: versionAttributes,
				},
			},

			"ref": meshRefByUuid(meshRefOptions{Kind: client.MeshObjectKind.BuildingBlockDefinition, Description: "Reference to this building block definition. Reuse in `version_spec.dependency_refs` of other building block definitions.", Output: true}),
		},
	}
}
