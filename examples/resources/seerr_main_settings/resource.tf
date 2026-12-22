resource "seerr_main_settings" "this" {
  application_title        = "Seerr"
  application_url          = "https://requests.example.com"
  default_permissions      = 32
  local_login              = true
  media_server_login       = true
  partial_requests_enabled = true
  streaming_region         = "US"
}
