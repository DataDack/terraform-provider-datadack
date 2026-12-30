package monitoring_test

import (
	"testing"

	"github.com/DataDack/datadack-go/datadacktest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	pt "github.com/DataDack/terraform-provider-datadack/internal/providertest"
)

const (
	webhook = "webhook = {\n  url = \"https://example.com/alerts\"\n  secret = \"x\"\n}\n"
	discord = "discord = {\n  webhook_url = \"https://discord.com/api/webhooks/1/x\"\n}\n"
)

func channel(fields string) string {
	return "resource \"datadack_alert_channel\" \"ops\" {\n  name = \"ops\"\n" + fields + "}\n"
}

func TestChannel(t *testing.T) {
	const name = "datadack_alert_channel.ops"
	s := datadacktest.New(t)
	pt.Run(t, s,
		resource.TestStep{Config: channel(webhook + "enabled = false\n"), Check: pt.All(pt.Value(name, "enabled", "false"), pt.Value(name, "min_severity", "warning"))},
		resource.TestStep{ResourceName: name, ImportState: true, ImportStateVerify: true, ImportStateVerifyIgnore: []string{"webhook"}},
		resource.TestStep{Config: channel(webhook + "min_severity = \"critical\"\n"), ConfigPlanChecks: pt.Will(name, plancheck.ResourceActionUpdate)},
		resource.TestStep{Config: channel("webhook = {\n  url = \"https://example.com/other\"\n}\n"), ConfigPlanChecks: pt.Will(name, plancheck.ResourceActionUpdate)},
		resource.TestStep{Config: channel(discord), ConfigPlanChecks: pt.Will(name, plancheck.ResourceActionDestroyBeforeCreate)},
		resource.TestStep{PreConfig: func() { s.Drop("channel", pt.Only(t, s, "channel")) }, Config: channel(discord), ConfigPlanChecks: pt.Will(name, plancheck.ResourceActionCreate)},
	)
}

// It exists although its test message did not arrive, so it must be kept.
func TestChannelThatGetsNothing(t *testing.T) {
	s := datadacktest.New(t)
	s.FailProvisioning("the webhook answered 404")
	pt.Run(t, s, resource.TestStep{Config: channel(webhook)}, resource.TestStep{Config: channel(webhook), ConfigPlanChecks: pt.Will("datadack_alert_channel.ops", plancheck.ResourceActionNoop)})
}

func TestChannelMistakes(t *testing.T) {
	for want, fields := range map[string]string{
		"one (and only one) of":    discord + webhook,
		"must begin with https://": "webhook = {\n  url = \"http://example.com\"\n}\n",
	} {
		t.Run(want, func(t *testing.T) {
			pt.Run(t, datadacktest.New(t), resource.TestStep{Config: channel(fields), PlanOnly: true, ExpectError: pt.Matches(want)})
		})
	}
}

func alarm(fields string) string {
	return channel(webhook) + `
resource "datadack_alarm" "cpu" {
  name       = "cpu"
  namespace  = "pve/instance"
  metric     = "cpu_used_pct"
  statistic  = "avg"
  comparison = "gt"
` + fields + "}\n"
}

func TestAlarm(t *testing.T) {
	const name = "datadack_alarm.cpu"
	s := datadacktest.New(t)
	full := "description = \"x\"\ndimensions = { instance_id = \"i\" }\nthreshold = 80.5\nevaluation_periods = 3\ndatapoints_to_alarm = 2\nchannel = [{ channel_id = datadack_alert_channel.ops.id }]\n"
	pt.Run(t, s,
		resource.TestStep{Config: alarm(full + "enabled = false\n"), Check: pt.All(pt.Value(name, "enabled", "false"), pt.Value(name, "channel.0.on.#", "2"), pt.Value(name, "period_seconds", "60"))},
		resource.TestStep{ResourceName: name, ImportState: true, ImportStateVerify: true},
		// Turning it on does not make it forget its state.
		resource.TestStep{PreConfig: func() { s.Change("alarm", pt.Only(t, s, "alarm"), datadacktest.Object{"state": "OK"}) }, Config: alarm(full), Check: func(*terraform.State) error {
			if o := s.All("alarm")[0]; o["state"] != "OK" || o["enabled"] != true {
				t.Errorf("got %v", o)
			}
			return nil
		}},
		resource.TestStep{Config: alarm("threshold = 0\nevaluation_periods = 5\nmissing_data = \"breaching\"\nseverity = \"critical\"\n"), ConfigPlanChecks: pt.Will(name, plancheck.ResourceActionUpdate),
			Check: pt.All(pt.Value(name, "datapoints_to_alarm", "5"), pt.Value(name, "threshold", "0"), resource.TestCheckNoResourceAttr(name, "channel"), resource.TestCheckNoResourceAttr(name, "dimensions"))},
		resource.TestStep{PreConfig: func() { s.Drop("alarm", pt.Only(t, s, "alarm")) }, Config: alarm(full), ConfigPlanChecks: pt.Will(name, plancheck.ResourceActionCreate)},
	)
}

func TestAlarmMistakes(t *testing.T) {
	for want, fields := range map[string]string{
		"cannot be more than evaluation_periods": "threshold = 1\nevaluation_periods = 1\ndatapoints_to_alarm = 2\n",
		"must be a multiple of 60":               "threshold = 1\nevaluation_periods = 1\nperiod_seconds = 90\n",
	} {
		t.Run(want, func(t *testing.T) {
			pt.Run(t, datadacktest.New(t), resource.TestStep{Config: alarm(fields), PlanOnly: true, ExpectError: pt.Matches(want)})
		})
	}
}
