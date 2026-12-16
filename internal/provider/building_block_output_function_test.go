package provider

import (
	"maps"
	"math/big"
	"regexp"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
)

func TestAccBuildingBlockOutputFunction(t *testing.T) {
	t.Run("decodes by value type", func(t *testing.T) {
		ApplyAndTest(t, resource.TestCase{
			Steps: []resource.TestStep{{
				Config: hclStep(t, "functions/building_block_output", 1, nil),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownOutputValue("name", knownvalue.StringExact("my-name")),
					statecheck.ExpectKnownOutputValue("size", knownvalue.NumberExact(big.NewFloat(16))),
					statecheck.ExpectKnownOutputValue("zones", knownvalue.ListExact([]knownvalue.Check{
						knownvalue.StringExact("a"), knownvalue.StringExact("b"),
					})),
					statecheck.ExpectKnownOutputValue("script", knownvalue.StringExact("echo hello")),
					statecheck.ExpectKnownOutputValue("config", knownvalue.ObjectExact(map[string]knownvalue.Check{
						"region":   knownvalue.StringExact("eu"),
						"replicas": knownvalue.NumberExact(big.NewFloat(3)),
						"tags":     knownvalue.ListExact([]knownvalue.Check{knownvalue.StringExact("x")}),
						"extra":    knownvalue.Null(),
					})),
					statecheck.ExpectKnownOutputValue("config_region", knownvalue.StringExact("eu")),
					statecheck.ExpectKnownOutputValue("name_with_null_fallback", knownvalue.StringExact("my-name")),
				},
			}},
		})
	})

	failed := hclStepVars{"succeeded": "false", "action": "REVIEW_ERRORS", "health_status": "FAILED"}
	succeeded := hclStepVars{"succeeded": "true", "action": "NO_ACTION", "health_status": "SUCCEEDED"}
	withFallback := func(vars hclStepVars, fallback string) hclStepVars {
		vars = maps.Clone(vars)
		vars["fallback"] = fallback
		return vars
	}

	t.Run("missing output of a failed building block returns the fallback", func(t *testing.T) {
		ApplyAndTest(t, resource.TestCase{
			Steps: []resource.TestStep{{
				Config: hclStep(t, "functions/building_block_output/output_missing", 1, withFallback(failed, `, "fallback"`)),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownOutputValue("result", knownvalue.StringExact("fallback")),
				},
			}},
		})
	})

	t.Run("missing output of a failed building block returns an object fallback", func(t *testing.T) {
		ApplyAndTest(t, resource.TestCase{
			Steps: []resource.TestStep{{
				Config: hclStep(t, "functions/building_block_output/output_missing", 1, withFallback(failed, `, { region = "none" }`)),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownOutputValue("result", knownvalue.ObjectExact(map[string]knownvalue.Check{
						"region": knownvalue.StringExact("none"),
					})),
				},
			}},
		})
	})

	t.Run("missing output of a failed building block without fallback is an error", func(t *testing.T) {
		ApplyAndTest(t, resource.TestCase{
			Steps: []resource.TestStep{{
				Config:      hclStep(t, "functions/building_block_output/output_missing", 1, withFallback(failed, "")),
				ExpectError: functionErrorPattern(`building block output "missing" is missing, the building block did not succeed (action REVIEW_ERRORS, health_status FAILED)`),
			}},
		})
	})

	t.Run("missing output of a succeeded building block is an error even with a fallback", func(t *testing.T) {
		ApplyAndTest(t, resource.TestCase{
			Steps: []resource.TestStep{{
				Config:      hclStep(t, "functions/building_block_output/output_missing", 1, withFallback(succeeded, `, "fallback"`)),
				ExpectError: functionErrorPattern(`building block output "missing" does not exist, the building block succeeded with the outputs [name]`),
			}},
		})
	})

	t.Run("more than one fallback is an error", func(t *testing.T) {
		ApplyAndTest(t, resource.TestCase{
			Steps: []resource.TestStep{{
				Config:      hclStep(t, "functions/building_block_output/output_missing", 1, withFallback(failed, `, "a", "b"`)),
				ExpectError: functionErrorPattern(`Give at most one fallback value`),
			}},
		})
	})

	t.Run("unknown status returns unknown", func(t *testing.T) {
		ApplyAndTest(t, resource.TestCase{
			Steps: []resource.TestStep{{
				Config: hclStep(t, "functions/building_block_output/status_unknown", 1, nil),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectUnknownOutputValue("name")},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownOutputValue("name", knownvalue.StringExact("my-name")),
					statecheck.ExpectKnownOutputValue("name_with_null_fallback", knownvalue.StringExact("my-name")),
				},
			}},
		})
	})
}

func functionErrorPattern(message string) *regexp.Regexp {
	return regexp.MustCompile(strings.ReplaceAll(regexp.QuoteMeta(message), " ", `\s+`))
}
