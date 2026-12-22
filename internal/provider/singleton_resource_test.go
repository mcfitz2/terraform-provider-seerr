package provider

import (
	"strconv"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccMainSettings(t *testing.T) {
	cfg := func(title string, partial bool) string {
		p := "false"
		if partial {
			p = "true"
		}
		return `
resource "seerr_main_settings" "this" {
  application_title        = "` + title + `"
  streaming_region         = "US"
  partial_requests_enabled = ` + p + `
  movie_quota_limit        = 5
  movie_quota_days         = 7
}
`
	}
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: cfg("Acc Seerr", true),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("seerr_main_settings.this", "id", "main"),
					resource.TestCheckResourceAttr("seerr_main_settings.this", "application_title", "Acc Seerr"),
					resource.TestCheckResourceAttr("seerr_main_settings.this", "partial_requests_enabled", "true"),
					resource.TestCheckResourceAttr("seerr_main_settings.this", "movie_quota_limit", "5"),
					resource.TestCheckResourceAttr("seerr_main_settings.this", "movie_quota_days", "7"),
					resource.TestCheckResourceAttrSet("seerr_main_settings.this", "local_login"),
					resource.TestCheckResourceAttrSet("seerr_main_settings.this", "media_server_type"),
				),
			},
			{
				Config: cfg("Renamed", false),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("seerr_main_settings.this", "application_title", "Renamed"),
					resource.TestCheckResourceAttr("seerr_main_settings.this", "partial_requests_enabled", "false"),
					resource.TestCheckResourceAttr("seerr_main_settings.this", "movie_quota_limit", "5"),
				),
			},
			{
				ResourceName:      "seerr_main_settings.this",
				ImportState:       true,
				ImportStateId:     "main",
				ImportStateVerify: true,
			},
		},
	})
}

func TestAccPushover(t *testing.T) {
	cfg := func(types int, sound string) string {
		return `
resource "seerr_notification_pushover" "this" {
  enabled      = true
  types        = ` + itoa(types) + `
  access_token = "a0000000000000000000000000000a"
  user_token   = "u0000000000000000000000000000u"
  sound        = "` + sound + `"
}
`
	}
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: cfg(2448, ""),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("seerr_notification_pushover.this", "id", "pushover"),
					resource.TestCheckResourceAttr("seerr_notification_pushover.this", "enabled", "true"),
					resource.TestCheckResourceAttr("seerr_notification_pushover.this", "types", "2448"),
					resource.TestCheckResourceAttr("seerr_notification_pushover.this", "user_token", "u0000000000000000000000000000u"),
					resource.TestCheckResourceAttrSet("seerr_notification_pushover.this", "embed_poster"),
				),
			},
			{
				Config: cfg(8, "pushover"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("seerr_notification_pushover.this", "types", "8"),
					resource.TestCheckResourceAttr("seerr_notification_pushover.this", "sound", "pushover"),
					resource.TestCheckResourceAttr("seerr_notification_pushover.this", "access_token", "a0000000000000000000000000000a"),
				),
			},
			{
				ResourceName:      "seerr_notification_pushover.this",
				ImportState:       true,
				ImportStateId:     "pushover",
				ImportStateVerify: true,
			},
		},
	})
}

func itoa(n int) string { return strconv.Itoa(n) }
