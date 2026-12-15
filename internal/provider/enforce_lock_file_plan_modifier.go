package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const enforceLockFileModifierDescription = "When omitted, keeps the value of an existing OpenTofu implementation. " +
	"A new OpenTofu implementation gets `true`."

type enforceLockFileModifier struct{}

var _ planmodifier.Bool = enforceLockFileModifier{}

func (enforceLockFileModifier) Description(context.Context) string {
	return enforceLockFileModifierDescription
}

func (enforceLockFileModifier) MarkdownDescription(context.Context) string {
	return enforceLockFileModifierDescription
}

func (enforceLockFileModifier) PlanModifyBool(ctx context.Context, req planmodifier.BoolRequest, resp *planmodifier.BoolResponse) {
	if !req.ConfigValue.IsNull() {
		return
	}
	if !req.StateValue.IsNull() {
		resp.PlanValue = req.StateValue
		return
	}
	var priorImplementation types.Object
	if !req.State.Raw.IsNull() {
		resp.Diagnostics.Append(req.State.GetAttribute(ctx, req.Path.ParentPath(), &priorImplementation)...)
		if resp.Diagnostics.HasError() {
			return
		}
	}
	resp.PlanValue = types.BoolValue(priorImplementation.IsNull())
}
