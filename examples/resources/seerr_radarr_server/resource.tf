resource "seerr_radarr_server" "radarr" {
  name                 = "Radarr"
  hostname             = "radarr.radarr.svc.cluster.local"
  port                 = 7878
  api_key              = var.radarr_api_key
  use_ssl              = false
  active_profile_id    = 1
  active_profile_name  = "Any"
  active_directory     = "/movies"
  minimum_availability = "released"
  is_4k                = false
  is_default           = true
}
