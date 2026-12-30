package iam_test

import (
	"testing"

	"github.com/DataDack/datadack-go/datadacktest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	pt "github.com/DataDack/terraform-provider-datadack/internal/providertest"
)

func policy(fields string) string {
	return `
resource "datadack_iam_policy" "look" {
  name     = "look"
  document = jsonencode({ Version = "2012-10-17", Statement = [{ Resource = "*", Effect = "Allow", Action = ["vm:instances:list"] }] })
  ` + fields + "\n}\n"
}

func TestPolicy(t *testing.T) {
	const name = "datadack_iam_policy.look"
	pt.Run(t, datadacktest.New(t),
		resource.TestStep{Config: policy(`description = "Reads"`)},
		resource.TestStep{ResourceName: name, ImportState: true, ImportStateVerify: true},
		// Another order and other spaces are kept as they are written: the plan after
		// this one, which Run looks at, is empty.
		resource.TestStep{Config: `
resource "datadack_iam_policy" "look" {
  name        = "look"
  description = "Reads"
  document    = <<-EOT
    { "Statement": [ { "Action": ["vm:instances:list"], "Effect": "Allow", "Resource": "*" } ],
      "Version": "2012-10-17" }
  EOT
}`, ConfigPlanChecks: pt.Will(name, plancheck.ResourceActionUpdate)},
		resource.TestStep{Config: policy(""), ConfigPlanChecks: pt.Will(name, plancheck.ResourceActionUpdate), Check: resource.TestCheckNoResourceAttr(name, "description")},
	)
}

func TestPolicyMistakes(t *testing.T) {
	pt.Run(t, datadacktest.New(t), resource.TestStep{Config: `resource "datadack_iam_policy" "x" {
  name = "x1"
  document = "allow all"
}`, PlanOnly: true, ExpectError: pt.Matches("Invalid JSON")})
}

const user = `
data "datadack_user" "asha" {
  email = "asha@example.com"
}
`

const joined = user + `
resource "datadack_iam_role" "ops" {
  name        = "ops"
  description = "Runs things"
}
resource "datadack_iam_group" "team" {
  name = "team"
}
resource "datadack_iam_role_assignment" "asha" {
  user_id = data.datadack_user.asha.id
  role_id = datadack_iam_role.ops.id
}
resource "datadack_iam_group_membership" "asha" {
  group_id = datadack_iam_group.team.id
  user_id  = data.datadack_user.asha.id
}
resource "datadack_iam_policy_attachment" "user" {
  policy_id = datadack_iam_policy.look.id
  user_id   = data.datadack_user.asha.id
}
resource "datadack_iam_policy_attachment" "group" {
  policy_id = datadack_iam_policy.look.id
  group_id  = datadack_iam_group.team.id
}
resource "datadack_iam_policy_attachment" "role" {
  policy_id = datadack_iam_policy.look.id
  role_id   = datadack_iam_role.ops.id
}
`

func TestWhoGetsWhat(t *testing.T) {
	s := datadacktest.New(t)
	steps := []resource.TestStep{{Config: policy("") + joined, Check: pt.Value("data.datadack_user.asha", "name", "Asha")}}
	for _, name := range []string{"datadack_iam_role.ops", "datadack_iam_group.team", "datadack_iam_role_assignment.asha", "datadack_iam_group_membership.asha",
		"datadack_iam_policy_attachment.user", "datadack_iam_policy_attachment.group", "datadack_iam_policy_attachment.role"} {
		steps = append(steps, resource.TestStep{ResourceName: name, ImportState: true, ImportStateVerify: true})
	}
	// What was taken away in the console comes back.
	gone := func() {
		for _, kind := range []string{"attachment", "userrole", "groupuser"} {
			for _, o := range s.All(kind) {
				s.Drop(kind, o["id"].(string))
			}
		}
	}
	steps = append(steps,
		resource.TestStep{PreConfig: gone, Config: policy("") + joined, ConfigPlanChecks: pt.Will("datadack_iam_policy_attachment.role", plancheck.ResourceActionCreate)},
		// A policy that is in use goes after what uses it.
		resource.TestStep{Config: user},
	)
	pt.Run(t, s, steps...)
}

func TestAttachmentThatIsThere(t *testing.T) {
	s := datadacktest.New(t)
	config := policy("") + `
resource "datadack_iam_policy_attachment" "x" {
  policy_id = datadack_iam_policy.look.id
  user_id   = "` + datadacktest.UserID + "\"\n}\n"
	pt.Run(t, s,
		resource.TestStep{Config: policy("")},
		resource.TestStep{PreConfig: func() {
			s.Put("attachment", datadacktest.Object{"id": "there", "principal_type": "user", "principal_id": datadacktest.UserID, "policy_id": pt.Only(t, s, "iampolicy")})
		}, Config: config, ExpectError: pt.Matches("import it with the id user/" + datadacktest.UserID)},
		resource.TestStep{PreConfig: func() { s.Drop("attachment", "there") }, Config: config},
	)
}

func key(fields string) string {
	return user + "resource \"datadack_access_key\" \"ci\" {\n  user_id = data.datadack_user.asha.id\n  name = \"ci\"\n" + fields + "\n}\n"
}

func TestAccessKey(t *testing.T) {
	const name = "datadack_access_key.ci"
	s := datadacktest.New(t)
	limited := "scopes = [\"vm:*\", \"vpc:networks:list\"]\nexpires_at = \"2027-06-30T05:30:00+05:30\"\n"
	pt.Run(t, s,
		resource.TestStep{Config: key(limited + "enabled = false"), Check: pt.All(resource.TestCheckResourceAttrSet(name, "secret_access_key"), resource.TestCheckResourceAttrSet(name, "access_key_id"),
			pt.Value(name, "enabled", "false"), pt.Value(name, "expires_at", "2027-06-30T05:30:00+05:30"))},
		resource.TestStep{Config: key(limited), ConfigPlanChecks: pt.Will(name, plancheck.ResourceActionUpdate), Check: pt.All(pt.Value(name, "enabled", "true"), resource.TestCheckResourceAttrSet(name, "secret_access_key"))},
		resource.TestStep{ResourceName: name, ImportState: true, ImportStateVerify: true, ImportStateVerifyIgnore: []string{"secret_access_key", "expires_at"},
			ImportStateIdFunc: func(*terraform.State) (string, error) {
				return datadacktest.UserID + "/" + pt.Only(t, s, "accesskey"), nil
			}},
		resource.TestStep{Config: key(""), ConfigPlanChecks: pt.Will(name, plancheck.ResourceActionDestroyBeforeCreate)},
		resource.TestStep{PreConfig: func() { s.Drop("accesskey", pt.Only(t, s, "accesskey")) }, Config: key(""), ConfigPlanChecks: pt.Will(name, plancheck.ResourceActionCreate)},
	)
}

func TestAccessKeyMistakes(t *testing.T) {
	for want, fields := range map[string]string{
		"must be an action like": `scopes = ["vm:instances"]`,
		"must be a time such as": `expires_at = "tomorrow"`,
		"at least 1 elements":    `scopes = []`,
	} {
		t.Run(want, func(t *testing.T) {
			pt.Run(t, datadacktest.New(t), resource.TestStep{Config: key(fields), PlanOnly: true, ExpectError: pt.Matches(want)})
		})
	}
}

func TestLookups(t *testing.T) {
	s := datadacktest.New(t)
	s.Put("iampolicy", datadacktest.Object{"id": "ready", "name": "ReadOnlyAccess", "description": "Reads", "document": "{}", "is_managed": true})
	t.Cleanup(func() { s.Drop("iampolicy", "ready") })
	pt.Run(t, s,
		resource.TestStep{Config: `data "datadack_iam_policy" "read" { name = "ReadOnlyAccess" }`, Check: pt.All(pt.Value("data.datadack_iam_policy.read", "id", "ready"), pt.Value("data.datadack_iam_policy.read", "managed", "true"))},
		resource.TestStep{Config: `data "datadack_user" "x" { email = "nobody@example.com" }`, ExpectError: pt.Matches("no member nobody@example.com")},
		resource.TestStep{PreConfig: func() { s.Drop("iampolicy", "ready") }, Config: user},
	)
}
