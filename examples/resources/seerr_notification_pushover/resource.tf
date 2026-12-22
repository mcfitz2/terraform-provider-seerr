resource "seerr_notification_pushover" "this" {
  enabled      = true
  types        = 2448
  access_token = var.pushover_access_token
  user_token   = var.pushover_user_token
}
