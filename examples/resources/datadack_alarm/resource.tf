resource "datadack_alert_channel" "ops" {
  name = "ops"

  webhook = {
    url    = "https://example.com/alerts"
    secret = "at-least-something-long"
  }
}

variable "instance_id" {
  description = "A VM of an auto scaling group."
  type        = string
  default     = "0193b1c2-0000-7000-8000-000000000001"
}

# More than 80 % in 4 of the last 5 minutes.
resource "datadack_alarm" "cpu" {
  name       = "web-cpu"
  namespace  = "pve/instance"
  metric     = "cpu_used_pct"
  dimensions = { instance_id = var.instance_id }

  statistic           = "avg"
  comparison          = "gt"
  threshold           = 80
  evaluation_periods  = 5
  datapoints_to_alarm = 4
  severity            = "critical"

  channel = [{ channel_id = datadack_alert_channel.ops.id }]
}
