package provider

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"maps"
	"math/big"
	"slices"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/function"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/meshcloud/meshstack-cli/client"
)

type buildingBlockOutputFunction struct{}

func NewBuildingBlockOutputFunction() function.Function {
	return buildingBlockOutputFunction{}
}

func (f buildingBlockOutputFunction) Metadata(ctx context.Context, request function.MetadataRequest, response *function.MetadataResponse) {
	response.Name = "building_block_output"
}

func (f buildingBlockOutputFunction) Definition(ctx context.Context, request function.DefinitionRequest, response *function.DefinitionResponse) {
	response.Definition = function.Definition{
		Parameters: []function.Parameter{
			function.DynamicParameter{
				Name:                "status",
				AllowNullValue:      true,
				AllowUnknownValues:  true,
				MarkdownDescription: "The `status` of a `meshstack_building_block` resource or data source.",
			},
			function.StringParameter{
				Name:                "name",
				MarkdownDescription: "The name of the output.",
			},
		},
		VariadicParameter: function.DynamicParameter{
			Name:                "fallback",
			AllowNullValue:      true,
			AllowUnknownValues:  true,
			MarkdownDescription: "At most one value, returned when the output is missing and the building block did not succeed.",
		},
		Return:  function.DynamicReturn{},
		Summary: "Read and decode an output of a building block",
		MarkdownDescription: "Returns the output `name` from the `status` of a `meshstack_building_block`, decoded by its " +
			"`value_type`. A `CODE` output returns the value its code holds, for example an object; every other type " +
			"returns the decoded `value`, such as a string, a number or a list. This replaces " +
			"`jsondecode(status.outputs[\"name\"].value)`, and `jsondecode(jsondecode(...))` for `CODE`.\n\n" +
			"When the output is missing, the result depends on `status.succeeded`:\n\n" +
			"| Output | `succeeded` | Result |\n" +
			"|---|---|---|\n" +
			"| present | any | the decoded value |\n" +
			"| missing | `false`, for a failed run and for one still pending or in progress | `fallback` when given, otherwise an error that names the output, `action` and `health_status` |\n" +
			"| missing | `true` | always an error, so a misspelled name cannot hide behind `fallback` |\n" +
			"| unknown | any | unknown |\n\n" +
			"A `fallback` lets a configuration still plan, for example a destroy, after a building block failed before " +
			"it wrote its outputs, and a misspelled output name still fails. OpenTofu does not pass a `null` argument to a " +
			"provider function, so give a fallback of the output's type, such as `\"\"` or `{}`. While `status` or its " +
			"`outputs` are unknown during planning, for example because the building block runs again, the result is unknown.",
	}
}

func (f buildingBlockOutputFunction) Run(ctx context.Context, request function.RunRequest, response *function.RunResponse) {
	var status types.Dynamic
	var name string
	var fallbacks types.Tuple
	if response.Error = request.Arguments.Get(ctx, &status, &name, &fallbacks); response.Error != nil {
		return
	}
	if len(fallbacks.Elements()) > 1 {
		response.Error = function.NewArgumentFuncError(2, "Give at most one fallback value.")
		return
	}

	result, err := buildingBlockOutput(status, name, fallbacks.Elements())
	if err != nil {
		response.Error = function.NewFuncError(err.Error())
		return
	}
	response.Error = response.Result.Set(ctx, result)
}

func buildingBlockOutput(status types.Dynamic, name string, fallbacks []attr.Value) (types.Dynamic, error) {
	if status.IsUnknown() || status.IsUnderlyingValueUnknown() {
		return types.DynamicUnknown(), nil
	}

	outputs := attributeOf(status, "outputs")
	if outputs != nil && outputs.IsUnknown() {
		return types.DynamicUnknown(), nil
	}
	if output := attributeOf(outputs, name); output != nil {
		return decodeBuildingBlockOutput(name, output)
	}

	succeeded := attributeOf(status, "succeeded")
	if succeeded != nil && succeeded.IsUnknown() {
		return types.DynamicUnknown(), nil
	}
	if succeeded, ok := succeeded.(types.Bool); ok && succeeded.ValueBool() {
		return types.Dynamic{}, fmt.Errorf("building block output %q does not exist, the building block succeeded with the outputs [%s]",
			name, strings.Join(slices.Sorted(maps.Keys(attributesOf(outputs))), ", "))
	}
	if len(fallbacks) == 1 {
		if fallback, ok := fallbacks[0].(types.Dynamic); ok {
			return fallback, nil
		}
		return types.DynamicValue(fallbacks[0]), nil
	}
	return types.Dynamic{}, fmt.Errorf("building block output %q is missing, the building block did not succeed (action %s, health_status %s)",
		name, stringAttributeOf(status, "action"), stringAttributeOf(status, "health_status"))
}

func decodeBuildingBlockOutput(name string, output attr.Value) (types.Dynamic, error) {
	if output.IsUnknown() {
		return types.DynamicUnknown(), nil
	}
	value, ok := attributeOf(output, "value").(types.String)
	if !ok {
		return types.Dynamic{}, fmt.Errorf("building block output %q has no string attribute value", name)
	}
	if value.IsUnknown() {
		return types.DynamicUnknown(), nil
	}
	if value.IsNull() {
		return types.DynamicNull(), nil
	}

	encoded := jsontext.Value(value.ValueString())
	if stringAttributeOf(output, "value_type") == client.MeshBuildingBlockIOTypeCode.String() && encoded.Kind() == '"' {
		var code string
		if err := json.Unmarshal(encoded, &code); err != nil {
			return types.Dynamic{}, fmt.Errorf("building block output %q holds no valid JSON: %w", name, err)
		}
		if !jsontext.Value(code).IsValid() {
			return types.DynamicValue(types.StringValue(code)), nil
		}
		encoded = jsontext.Value(code)
	}

	decoded, err := attrValueFromJSON(encoded)
	if err != nil {
		return types.Dynamic{}, fmt.Errorf("building block output %q holds no valid JSON: %w", name, err)
	}
	return types.DynamicValue(decoded), nil
}

func attrValueFromJSON(encoded jsontext.Value) (attr.Value, error) {
	if err := encoded.Compact(); err != nil {
		return nil, err
	}
	switch encoded.Kind() {
	case 'n':
		return types.DynamicNull(), nil
	case 't', 'f':
		return types.BoolValue(encoded.Kind() == 't'), nil
	case '"':
		var s string
		err := json.Unmarshal(encoded, &s)
		return types.StringValue(s), err
	case '0':
		number, _, err := big.ParseFloat(string(encoded), 10, 512, big.ToNearestEven)
		return types.NumberValue(number), err
	case '[':
		var elements []jsontext.Value
		if err := json.Unmarshal(encoded, &elements); err != nil {
			return nil, err
		}
		values := make([]attr.Value, len(elements))
		valueTypes := make([]attr.Type, len(elements))
		for i, element := range elements {
			value, err := attrValueFromJSON(element)
			if err != nil {
				return nil, err
			}
			values[i], valueTypes[i] = value, value.Type(context.Background())
		}
		tuple, diags := types.TupleValue(valueTypes, values)
		return tuple, errorFromDiags(diags)
	case '{':
		var members map[string]jsontext.Value
		if err := json.Unmarshal(encoded, &members); err != nil {
			return nil, err
		}
		values := make(map[string]attr.Value, len(members))
		valueTypes := make(map[string]attr.Type, len(members))
		for key, member := range members {
			value, err := attrValueFromJSON(member)
			if err != nil {
				return nil, err
			}
			values[key], valueTypes[key] = value, value.Type(context.Background())
		}
		object, diags := types.ObjectValue(valueTypes, values)
		return object, errorFromDiags(diags)
	}
	return nil, fmt.Errorf("unexpected JSON value %s", encoded)
}

func errorFromDiags(diags diag.Diagnostics) error {
	if !diags.HasError() {
		return nil
	}
	return fmt.Errorf("%s: %s", diags.Errors()[0].Summary(), diags.Errors()[0].Detail())
}

func stringAttributeOf(value attr.Value, name string) string {
	if value, ok := attributeOf(value, name).(types.String); ok && !value.IsNull() && !value.IsUnknown() {
		return value.ValueString()
	}
	return "unknown"
}

func attributeOf(value attr.Value, name string) attr.Value {
	return attributesOf(value)[name]
}

func attributesOf(value attr.Value) map[string]attr.Value {
	switch value := value.(type) {
	case types.Dynamic:
		return attributesOf(value.UnderlyingValue())
	case types.Object:
		return value.Attributes()
	case types.Map:
		return value.Elements()
	}
	return nil
}
