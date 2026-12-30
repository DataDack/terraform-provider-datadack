resource "datadack_alert_channel" "ops" {
  name = "ops"

  webhook = {
    url    = "https://example.com/alerts"
    secret = "at-least-something-long"
  }
}
