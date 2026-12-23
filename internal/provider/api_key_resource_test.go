package provider

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/meshcloud/terraform-provider-meshstack/internal/provider/acctest/xknownvalue"
)

func TestAccApiKey(t *testing.T) {
	suffix := acctest.RandString(8)
	vars := hclStepVars{"suffix": suffix}
	apiKeyAddr := "meshstack_api_key.example"
	var apiKeyUuid, rotatedSecret string
	importApiKey := func(*terraform.State) (string, error) { return apiKeyUuid, nil }

	ApplyAndTest(t, resource.TestCase{
		Steps: []resource.TestStep{
			{
				Config: hclStep(t, "resources/api_key", 1, vars),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(apiKeyAddr, plancheck.ResourceActionCreate),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(apiKeyAddr, tfjsonpath.New("metadata").AtMapKey("uuid"), xknownvalue.NotEmptyString(func(uuid string) error {
						apiKeyUuid = uuid
						return nil
					})),
					statecheck.ExpectKnownValue(apiKeyAddr, tfjsonpath.New("metadata").AtMapKey("owned_by_workspace"), knownvalue.StringExact("test-ws-"+suffix)),
					statecheck.ExpectKnownValue(apiKeyAddr, tfjsonpath.New("spec").AtMapKey("display_name"), knownvalue.StringExact("ci-key")),
					statecheck.ExpectKnownValue(apiKeyAddr, tfjsonpath.New("status").AtMapKey("client_id"), xknownvalue.NotEmptyString()),
					statecheck.ExpectKnownValue(apiKeyAddr, tfjsonpath.New("status").AtMapKey("client_secret"), xknownvalue.NotEmptyString()),
					statecheck.ExpectKnownValue(apiKeyAddr, tfjsonpath.New("status").AtMapKey("expires_at"), knownvalue.Null()),
				},
			},
			{
				Config: hclStep(t, "resources/api_key", 2, vars),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(apiKeyAddr, plancheck.ResourceActionUpdate),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(apiKeyAddr, tfjsonpath.New("spec").AtMapKey("display_name"), knownvalue.StringExact("updated-key")),
					statecheck.ExpectKnownValue(apiKeyAddr, tfjsonpath.New("status").AtMapKey("client_secret"), xknownvalue.NotEmptyString()),
				},
			},
			{
				Config: hclStep(t, "resources/api_key", 3, vars),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(apiKeyAddr, plancheck.ResourceActionUpdate),
						plancheck.ExpectUnknownValue(apiKeyAddr, tfjsonpath.New("status").AtMapKey("client_secret")),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(apiKeyAddr, tfjsonpath.New("spec").AtMapKey("expires_at"), knownvalue.StringExact("2099-06-30")),
					statecheck.ExpectKnownValue(apiKeyAddr, tfjsonpath.New("status").AtMapKey("expires_at"), knownvalue.StringExact("2099-07-01T00:00:00Z")),
					statecheck.ExpectKnownValue(apiKeyAddr, tfjsonpath.New("status").AtMapKey("client_secret"), xknownvalue.NotEmptyString(func(secret string) error {
						rotatedSecret = secret
						return nil
					})),
				},
			},
			{
				ResourceName:       apiKeyAddr,
				ImportState:        true,
				ImportStateKind:    resource.ImportBlockWithID,
				ImportStateIdFunc:  importApiKey,
				ExpectNonEmptyPlan: true,
				ImportPlanChecks: resource.ImportPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(apiKeyAddr, plancheck.ResourceActionUpdate),
						plancheck.ExpectUnknownValue(apiKeyAddr, tfjsonpath.New("status").AtMapKey("client_secret")),
						plancheck.ExpectKnownValue(apiKeyAddr, tfjsonpath.New("status").AtMapKey("expires_at"), knownvalue.StringExact("2099-07-01T00:00:00Z")),
					},
				},
			},
			{
				Config: hclStep(t, "resources/api_key", 5, vars),
			},
			{
				Config:             hclStep(t, "resources/api_key", 6, vars),
				ResourceName:       apiKeyAddr,
				ImportState:        true,
				ImportStateKind:    resource.ImportCommandWithID,
				ImportStateIdFunc:  importApiKey,
				ImportStatePersist: true,
			},
			{
				Config: hclStep(t, "resources/api_key", 7, vars),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(apiKeyAddr, plancheck.ResourceActionUpdate),
						plancheck.ExpectUnknownValue(apiKeyAddr, tfjsonpath.New("status").AtMapKey("client_secret")),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(apiKeyAddr, tfjsonpath.New("status").AtMapKey("client_secret"), xknownvalue.NotEmptyString(func(secret string) error {
						if secret == rotatedSecret {
							return fmt.Errorf("the apply after the import kept the secret %s", secret)
						}
						return nil
					})),
				},
			},
		},
	})
}

// An expires_at only known at apply time (e.g. from time_rotating) must still plan a rotation.
func TestAccApiKey_ExpiresAtUnknownUntilApply(t *testing.T) {
	vars := hclStepVars{"suffix": acctest.RandString(8)}
	apiKeyAddr := "meshstack_api_key.test"

	ApplyAndTest(t, resource.TestCase{
		Steps: []resource.TestStep{
			{
				Config: hclStep(t, "resources/api_key/expires_at_unknown_until_apply", 1, vars),
			},
			{
				Config: hclStep(t, "resources/api_key/expires_at_unknown_until_apply", 2, vars),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(apiKeyAddr, plancheck.ResourceActionUpdate),
						plancheck.ExpectUnknownValue(apiKeyAddr, tfjsonpath.New("status").AtMapKey("client_secret")),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(apiKeyAddr, tfjsonpath.New("spec").AtMapKey("expires_at"), knownvalue.StringExact("2099-06-30")),
					statecheck.ExpectKnownValue(apiKeyAddr, tfjsonpath.New("status").AtMapKey("client_secret"), xknownvalue.NotEmptyString()),
				},
			},
		},
	})
}
