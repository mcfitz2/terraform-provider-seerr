package provider

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// fakePlexSettings mimics Seerr's GET/POST /api/v1/settings/plex. A real
// Seerr validates every POST against Plex with the admin's Plex token, which
// a throwaway container does not have, so this resource is tested here.
func fakePlexSettings(t *testing.T) *httptest.Server {
	t.Helper()
	var mu sync.Mutex
	plex := map[string]any{"name": "", "ip": "", "port": 32400, "useSsl": false, "libraries": []any{}}
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Api-Key") != "unit-key" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		if r.URL.Path != "/api/v1/settings/plex" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		switch r.Method {
		case http.MethodGet:
		case http.MethodPost:
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			for k, v := range body {
				plex[k] = v
			}
			plex["name"] = "Fake Plex"
			plex["machineId"] = "abc123"
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		_ = json.NewEncoder(w).Encode(plex)
	}))
}

func TestPlexSettings(t *testing.T) {
	srv := fakePlexSettings(t)
	defer srv.Close()
	cfg := func(ip string) string {
		return fmt.Sprintf(`
provider "seerr" {
  url     = %q
  api_key = "unit-key"
}

resource "seerr_plex_settings" "this" {
  ip      = %q
  port    = 32400
  use_ssl = true
}
`, srv.URL, ip)
	}
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: cfg("192-168-1-10.abc.plex.direct"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("seerr_plex_settings.this", "id", "plex"),
					resource.TestCheckResourceAttr("seerr_plex_settings.this", "machine_id", "abc123"),
					resource.TestCheckResourceAttr("seerr_plex_settings.this", "use_ssl", "true"),
					resource.TestCheckNoResourceAttr("seerr_plex_settings.this", "web_app_url"),
				),
			},
			{
				Config: cfg("plex.plex.svc.cluster.local"),
				Check:  resource.TestCheckResourceAttr("seerr_plex_settings.this", "ip", "plex.plex.svc.cluster.local"),
			},
			{
				ResourceName:      "seerr_plex_settings.this",
				ImportState:       true,
				ImportStateId:     "plex",
				ImportStateVerify: true,
			},
		},
	})
}
