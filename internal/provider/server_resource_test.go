package provider

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/mcfitz2/terraform-provider-seerr/internal/client"
)

func testClient() *client.Client {
	return client.New(os.Getenv("SEERR_URL"), os.Getenv("SEERR_API_KEY"))
}

func radarrConfig(hostname string) string {
	return fmt.Sprintf(`
resource "seerr_radarr_server" "test" {
  name                = "Radarr"
  hostname            = %q
  port                = 7878
  api_key             = "00000000000000000000000000000001"
  active_profile_id   = 1
  active_profile_name = "Any"
  active_directory    = "/movies"
  is_default          = true
  tags                = [1, 2]
}
`, hostname)
}

func TestAccRadarrServer(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: radarrConfig("radarr"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("seerr_radarr_server.test", "id"),
					resource.TestCheckResourceAttr("seerr_radarr_server.test", "hostname", "radarr"),
					resource.TestCheckResourceAttr("seerr_radarr_server.test", "minimum_availability", "released"),
					resource.TestCheckResourceAttr("seerr_radarr_server.test", "use_ssl", "false"),
					resource.TestCheckResourceAttr("seerr_radarr_server.test", "tags.#", "2"),
				),
			},
			{
				// The media namespace split: only the hostname changes.
				// A key the provider does not model must survive the PUT.
				PreConfig: func() { injectExtraKey(t, "radarr") },
				Config:    radarrConfig("radarr.radarr.svc.cluster.local"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("seerr_radarr_server.test", "hostname", "radarr.radarr.svc.cluster.local"),
					checkExtraKeyKept("seerr_radarr_server.test", "radarr"),
				),
			},
			{
				ResourceName:      "seerr_radarr_server.test",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func TestAccSonarrServer(t *testing.T) {
	cfg := func(hostname string) string {
		return fmt.Sprintf(`
resource "seerr_sonarr_server" "test" {
  name                       = "Sonarr"
  hostname                   = %q
  port                       = 8989
  api_key                    = "00000000000000000000000000000002"
  active_profile_id          = 4
  active_profile_name        = "HD"
  active_directory           = "/tv"
  active_language_profile_id = 1
  enable_season_folders      = true
  is_default                 = true
}
`, hostname)
	}
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: cfg("sonarr"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("seerr_sonarr_server.test", "series_type", "standard"),
					resource.TestCheckResourceAttr("seerr_sonarr_server.test", "enable_season_folders", "true"),
					resource.TestCheckResourceAttr("seerr_sonarr_server.test", "anime_tags.#", "0"),
					resource.TestCheckNoResourceAttr("seerr_sonarr_server.test", "active_anime_profile_id"),
				),
			},
			{
				Config: cfg("sonarr.sonarr.svc.cluster.local"),
				Check:  resource.TestCheckResourceAttr("seerr_sonarr_server.test", "hostname", "sonarr.sonarr.svc.cluster.local"),
			},
			{
				ResourceName:      "seerr_sonarr_server.test",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

// injectExtraKey writes a key the provider does not model onto every entry.
func injectExtraKey(t *testing.T, kind string) {
	t.Helper()
	ctx := context.Background()
	c := testClient()
	var list []map[string]any
	if err := c.Do(ctx, http.MethodGet, "/settings/"+kind, nil, &list); err != nil {
		t.Fatal(err)
	}
	for _, e := range list {
		id := fmt.Sprint(e["id"])
		delete(e, "id")
		e["accTestExtra"] = "kept"
		if err := c.Do(ctx, http.MethodPut, "/settings/"+kind+"/"+id, e, nil); err != nil {
			t.Fatal(err)
		}
	}
}

func checkExtraKeyKept(name, kind string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[name]
		if !ok {
			return fmt.Errorf("%s not in state", name)
		}
		var list []map[string]any
		if err := testClient().Do(context.Background(), http.MethodGet, "/settings/"+kind, nil, &list); err != nil {
			return err
		}
		for _, e := range list {
			if fmt.Sprint(e["id"]) == rs.Primary.ID {
				if e["accTestExtra"] != "kept" {
					return fmt.Errorf("unmodeled key was dropped by update: %v", e)
				}
				return nil
			}
		}
		return fmt.Errorf("entry %s not found", rs.Primary.ID)
	}
}
