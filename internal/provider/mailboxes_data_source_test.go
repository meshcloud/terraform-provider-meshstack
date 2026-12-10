package provider

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	xknownvalue "github.com/meshcloud/terraform-provider-meshstack/internal/provider/acctest/xknownvalue"
)

func TestAccMailboxesDataSource(t *testing.T) {
	suffix := acctest.RandString(8)
	vars := hclStepVars{"suffix": suffix}
	securityMailbox := knownvalue.ObjectExact(map[string]knownvalue.Check{
		"metadata": xknownvalue.MapExact(map[string]knownvalue.Check{
			"uuid": xknownvalue.NotEmptyString(),
		}),
		"spec": xknownvalue.MapExact(map[string]knownvalue.Check{
			"email":         knownvalue.StringExact("security-" + suffix + "@example.com"),
			"topics":        knownvalue.SetExact([]knownvalue.Check{knownvalue.StringExact("SECURITY_ADVISORIES_AND_BREAKING_CHANGES")}),
			"platform_refs": knownvalue.SetExact([]knownvalue.Check{}),
		}),
	})

	ApplyAndTest(t, resource.TestCase{
		Steps: []resource.TestStep{
			{
				Config: hclStep(t, "data-sources/mailboxes", 1, vars),
			},
			{
				Config: hclStep(t, "data-sources/mailboxes", 2, vars),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("data.meshstack_mailboxes.security", tfjsonpath.New("mailboxes"), knownvalue.ListPartial(map[int]knownvalue.Check{0: knownvalue.NotNull()})),
				},
			},
			{
				Config: hclStep(t, "data-sources/mailboxes", 3, vars),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("data.meshstack_mailboxes.by_email", tfjsonpath.New("mailboxes"), knownvalue.ListExact([]knownvalue.Check{securityMailbox})),
				},
			},
		},
	})
}
