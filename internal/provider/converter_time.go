package provider

import (
	"time"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-go/tftypes"

	"github.com/meshcloud/terraform-provider-meshstack/internal/types/generic"
)

var timeConverters = generic.ConverterOptions{
	generic.WithValueFromConverterFor[time.Time](generic.ValueFromConverterForTypedNilHandler[string](),
		func(_ path.Path, in time.Time) (tftypes.Value, error) {
			if in.IsZero() {
				return generic.ValueFrom[*string](nil)
			}
			return generic.ValueFrom(in.Format(time.RFC3339))
		}),
	generic.WithValueToConverterFor[time.Time](func(_ path.Path, in tftypes.Value) (out time.Time, err error) {
		if in.IsKnown() && !in.IsNull() {
			var value string
			if err = in.As(&value); err != nil {
				return
			}
			out, err = time.Parse(time.RFC3339, value)
		}
		return
	}),
}
