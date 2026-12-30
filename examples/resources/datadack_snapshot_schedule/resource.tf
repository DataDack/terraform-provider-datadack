# Every night at 3:30, and the last 7 are kept.
resource "datadack_snapshot_schedule" "nightly" {
  name        = "nightly"
  frequency   = "daily"
  time_of_day = "03:30"
  keep_count  = 7
}
