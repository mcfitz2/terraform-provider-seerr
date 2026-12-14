terraform {
  required_providers {
    seerr = {
      source = "mcfitz2/seerr"
    }
  }
}

# url and api_key can also come from SEERR_URL and SEERR_API_KEY.
provider "seerr" {
  url     = "http://seerr.seerr.svc.cluster.local:5055"
  api_key = var.seerr_api_key
}
