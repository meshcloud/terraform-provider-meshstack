package provider

import (
	"fmt"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	xknownvalue "github.com/meshcloud/terraform-provider-meshstack/internal/provider/acctest/xknownvalue"
)

func TestAccMailboxResource(t *testing.T) {
	t.Parallel()

	t.Run("basic", func(t *testing.T) {
		vars := hclStepVars{}
		mailboxAddr := "meshstack_mailbox.example"
		var mailboxUuid string

		ApplyAndTest(t, resource.TestCase{
			Steps: []resource.TestStep{
				{
					Config: hclStep(t, "resources/mailbox/basic", 1, vars),
					ConfigPlanChecks: resource.ConfigPlanChecks{
						PreApply: []plancheck.PlanCheck{
							plancheck.ExpectResourceAction(mailboxAddr, plancheck.ResourceActionCreate),
						},
					},
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue(mailboxAddr, tfjsonpath.New("metadata").AtMapKey("uuid"), xknownvalue.NotEmptyString(func(uuid string) error {
							mailboxUuid = uuid
							return nil
						})),
						statecheck.ExpectKnownValue(mailboxAddr, tfjsonpath.New("spec"), xknownvalue.MapExact(map[string]knownvalue.Check{
							"email": knownvalue.StringExact("finops@example.com"),
							"topics": knownvalue.SetExact([]knownvalue.Check{
								knownvalue.StringExact("FINOPS_AND_BILLING"),
								knownvalue.StringExact("PRODUCT_RELEASES_AND_UPDATES"),
							}),
							"platform_refs": knownvalue.SetExact([]knownvalue.Check{}),
						})),
					},
				},
				{
					Config: hclStep(t, "resources/mailbox/basic", 2, vars),
					ConfigPlanChecks: resource.ConfigPlanChecks{
						PreApply: []plancheck.PlanCheck{
							plancheck.ExpectResourceAction(mailboxAddr, plancheck.ResourceActionUpdate),
						},
					},
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue(mailboxAddr, tfjsonpath.New("metadata").AtMapKey("uuid"), xknownvalue.NotEmptyString(func(uuid string) error {
							if uuid != mailboxUuid {
								return fmt.Errorf("expected the update to keep uuid %s, but is %s", mailboxUuid, uuid)
							}
							return nil
						})),
						statecheck.ExpectKnownValue(mailboxAddr, tfjsonpath.New("spec"), xknownvalue.MapExact(map[string]knownvalue.Check{
							"email":         knownvalue.StringExact("billing@example.com"),
							"topics":        knownvalue.SetExact([]knownvalue.Check{knownvalue.StringExact("FINOPS_AND_BILLING")}),
							"platform_refs": knownvalue.SetExact([]knownvalue.Check{}),
						})),
					},
				},
				{
					ResourceName:    mailboxAddr,
					ImportState:     true,
					ImportStateKind: resource.ImportBlockWithID,
					ImportStateIdFunc: func(*terraform.State) (string, error) {
						return mailboxUuid, nil
					},
				},
			},
		})
	})

	t.Run("platform", func(t *testing.T) {
		suffix := acctest.RandString(8)
		vars := hclStepVars{"suffix": suffix}
		mailboxAddr := "meshstack_mailbox.example_platform"
		platformTypeRef := knownvalue.ObjectExact(map[string]knownvalue.Check{
			"kind": knownvalue.StringExact("meshPlatformType"),
			"name": knownvalue.StringExact("TEST-PT-" + strings.ToUpper(suffix)),
			"uuid": knownvalue.Null(),
		})
		var mailboxUuid string

		ApplyAndTest(t, resource.TestCase{
			Steps: []resource.TestStep{
				{
					Config: hclStep(t, "resources/mailbox/platform", 1, vars),
					ConfigPlanChecks: resource.ConfigPlanChecks{
						PreApply: []plancheck.PlanCheck{
							plancheck.ExpectResourceAction(mailboxAddr, plancheck.ResourceActionCreate),
						},
					},
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue(mailboxAddr, tfjsonpath.New("spec"), xknownvalue.MapExact(map[string]knownvalue.Check{
							"email": knownvalue.StringExact("platform-team@example.com"),
							"topics": knownvalue.SetExact([]knownvalue.Check{
								knownvalue.StringExact("NEW_TENANT"),
								knownvalue.StringExact("REPLICATION_FAILED"),
								knownvalue.StringExact("PLATFORM_OPERATIONS"),
							}),
							"platform_refs": knownvalue.SetExact([]knownvalue.Check{
								platformTypeRef,
								knownvalue.ObjectExact(map[string]knownvalue.Check{
									"kind": knownvalue.StringExact("meshPlatform"),
									"name": knownvalue.Null(),
									"uuid": xknownvalue.NotEmptyString(),
								}),
							}),
						})),
					},
				},
				{
					Config: hclStep(t, "resources/mailbox/platform", 2, vars),
					ConfigPlanChecks: resource.ConfigPlanChecks{
						PreApply: []plancheck.PlanCheck{
							plancheck.ExpectResourceAction(mailboxAddr, plancheck.ResourceActionUpdate),
						},
					},
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue(mailboxAddr, tfjsonpath.New("metadata").AtMapKey("uuid"), xknownvalue.NotEmptyString(func(uuid string) error {
							mailboxUuid = uuid
							return nil
						})),
						statecheck.ExpectKnownValue(mailboxAddr, tfjsonpath.New("spec").AtMapKey("platform_refs"), knownvalue.SetExact([]knownvalue.Check{platformTypeRef})),
					},
				},
				{
					ResourceName:    mailboxAddr,
					ImportState:     true,
					ImportStateKind: resource.ImportBlockWithID,
					ImportStateIdFunc: func(*terraform.State) (string, error) {
						return mailboxUuid, nil
					},
				},
			},
		})
	})
}
