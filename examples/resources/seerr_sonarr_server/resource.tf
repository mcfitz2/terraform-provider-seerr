resource "seerr_sonarr_server" "sonarr" {
  name                       = "Sonarr"
  hostname                   = "sonarr.sonarr.svc.cluster.local"
  port                       = 8989
  api_key                    = var.sonarr_api_key
  active_profile_id          = 1
  active_profile_name        = "Any"
  active_directory           = "/tv"
  active_language_profile_id = 1
  enable_season_folders      = false
  is_default                 = true
}
