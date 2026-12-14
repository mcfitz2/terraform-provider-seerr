# terraform-provider-seerr

An OpenTofu (and Terraform-compatible) provider for the settings of a [Seerr](https://github.com/seerr-team/seerr)
instance (the merged Overseerr/Jellyseerr). It talks to Seerr's `/api/v1` API with the
`X-Api-Key` header.

Tested against Seerr v3.4.1.

## Resources

| Resource | Seerr API | Import ID |
|---|---|---|
| `seerr_radarr_server` | `/api/v1/settings/radarr[/:id]` | numeric entry id, e.g. `0` |
| `seerr_sonarr_server` | `/api/v1/settings/sonarr[/:id]` | numeric entry id, e.g. `1` |
| `seerr_plex_settings` | `/api/v1/settings/plex` | `plex` |

Find the entry ids with `GET /api/v1/settings/radarr` and `/settings/sonarr`.

## Example

```hcl
terraform {
  required_providers {
    seerr = {
      source = "mcfitz2/seerr"
    }
  }
}

provider "seerr" {
  url     = "http://seerr.seerr.svc.cluster.local:5055" # or SEERR_URL
  api_key = var.seerr_api_key                           # or SEERR_API_KEY
}

resource "seerr_radarr_server" "radarr" {
  name                 = "Radarr"
  hostname             = "radarr.radarr.svc.cluster.local"
  port                 = 7878
  api_key              = var.radarr_api_key
  active_profile_id    = 1
  active_profile_name  = "Any"
  active_directory     = "/movies"
  minimum_availability = "released"
  is_default           = true
}

resource "seerr_sonarr_server" "sonarr" {
  name                       = "Sonarr"
  hostname                   = "sonarr.sonarr.svc.cluster.local"
  port                       = 8989
  api_key                    = var.sonarr_api_key
  active_profile_id          = 1
  active_profile_name        = "Any"
  active_directory           = "/tv"
  active_language_profile_id = 1
  is_default                 = true
}

resource "seerr_plex_settings" "this" {
  ip      = "192-168-1-45.<machine-hash>.plex.direct"
  port    = 32400
  use_ssl = true
}

# Adopt existing settings without changing them:
import {
  to = seerr_radarr_server.radarr
  id = "0"
}
```

Full attribute reference: [docs/](docs/).

## Behavior

- **Optional attributes keep what Seerr has.** Every optional attribute is also computed.
  Leave it out of the configuration and the provider records Seerr's current value, so
  importing a live instance gives an empty plan. Removing an attribute from the
  configuration later does not reset it.
- **Updates keep unknown keys.** Seerr's `PUT /settings/{radarr,sonarr}/:id` replaces the
  whole entry, so the provider reads the entry first and changes only the attributes it
  manages. Keys a newer Seerr adds are kept.
- **`is_default` has a side effect.** Seerr clears `is_default` on the other servers of the
  same `is_4k` class when one is set. Manage at most one default per class.
- **Plex is validated by Seerr.** Every save of `seerr_plex_settings` makes Seerr connect to
  Plex with the admin user's Plex token; Seerr rejects the save if Plex does not answer.
  Destroying the resource only removes it from state. Plex libraries are not managed (Seerr
  fills them from a library sync).

## Not covered

- Jellyfin / Emby, Tautulli, notifications, users, main/general settings. The Plex,
  Radarr and Sonarr connections are the settings that point at other services.
- `activeProfileName` is not looked up from the profile id: Seerr stores both, and so
  does this provider.

## Development

```sh
go build ./...
go test ./...                    # unit tests (Plex resource against a fake API)
TF_ACC=1 go test ./internal/...  # acceptance tests
go generate ./...                # regenerate docs/
```

The acceptance tests start a throwaway `ghcr.io/seerr-team/seerr` container with
[testcontainers-go](https://golang.testcontainers.org/) (override the image with
`SEERR_IMAGE`). Seerr acts as user 1 for API key requests, and a fresh instance has no
users, so the test inserts a bare admin row into the container's SQLite database. They
never touch a real instance unless you set `SEERR_URL` yourself.

## Releases

Published on the [OpenTofu Registry](https://search.opentofu.org/provider/mcfitz2/seerr) only, as
`mcfitz2/seerr`. It is not on the Terraform Registry; Terraform users can point a
`provider_installation` mirror at the GitHub release assets.

Tag `vX.Y.Z` and push the tag. The `Release` workflow builds the archives with GoReleaser and
signs the checksums with the key in the `GPG_PRIVATE_KEY` repository secret
(`39EC6B65884722F2CE54C08793E8686D01C20787`, registered for the `mcfitz2` namespace on the
OpenTofu Registry). The registry picks up new GitHub releases by itself, usually within an hour.
