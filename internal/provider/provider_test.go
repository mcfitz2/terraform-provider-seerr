package provider

import (
	"context"
	"fmt"
	"io"
	"log"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
)

const (
	defaultSeerrImage = "ghcr.io/seerr-team/seerr:v3.4.1"
	accAPIKey         = "acceptance-test-api-key-0000000000000000"
)

var testAccProtoV6ProviderFactories = map[string]func() (tfprotov6.ProviderServer, error){
	"seerr": providerserver.NewProtocol6WithError(New("test")()),
}

// TestMain starts a throwaway Seerr container for acceptance tests unless
// SEERR_URL is already set. It never touches a real instance on its own.
func TestMain(m *testing.M) {
	if os.Getenv("TF_ACC") == "" || os.Getenv("SEERR_URL") != "" {
		os.Exit(m.Run())
	}
	ctx := context.Background()
	stop, err := startSeerr(ctx)
	if err != nil {
		log.Fatalf("start seerr container: %v", err)
	}
	code := m.Run()
	stop()
	os.Exit(code)
}

func startSeerr(ctx context.Context) (func(), error) {
	image := os.Getenv("SEERR_IMAGE")
	if image == "" {
		image = defaultSeerrImage
	}
	c, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: testcontainers.ContainerRequest{
			Image:        image,
			ExposedPorts: []string{"5055/tcp"},
			Env:          map[string]string{"API_KEY": accAPIKey, "LOG_LEVEL": "info"},
			WaitingFor:   wait.ForHTTP("/api/v1/status").WithPort("5055/tcp").WithStartupTimeout(3 * time.Minute),
		},
		Started: true,
	})
	if err != nil {
		return nil, err
	}
	stop := func() { _ = c.Terminate(context.Background()) }

	// The API key acts as user 1, and a fresh instance has no users until
	// someone signs in through Plex or Jellyfin. Insert a bare admin row
	// (permissions 2 = ADMIN) with the image's own sqlite3 module.
	script := `const s=require('sqlite3');const db=new s.Database('/app/config/db/db.sqlite3');` +
		`db.run("INSERT INTO user (email, permissions, avatar, userType, createdAt, updatedAt) VALUES ('acc@example.invalid', 2, '', 2, datetime('now'), datetime('now'))",` +
		`e=>{if(e){console.error(e);process.exit(1)}db.close()})`
	code, out, err := c.Exec(ctx, []string{"node", "-e", script})
	if err != nil {
		stop()
		return nil, fmt.Errorf("seed admin user: %w", err)
	}
	if code != 0 {
		b, _ := io.ReadAll(out)
		stop()
		return nil, fmt.Errorf("seed admin user: exit %d: %s", code, strings.TrimSpace(string(b)))
	}

	host, err := c.Host(ctx)
	if err != nil {
		stop()
		return nil, err
	}
	port, err := c.MappedPort(ctx, "5055/tcp")
	if err != nil {
		stop()
		return nil, err
	}
	os.Setenv("SEERR_URL", fmt.Sprintf("http://%s:%s", host, port.Port()))
	os.Setenv("SEERR_API_KEY", accAPIKey)
	return stop, nil
}

func testAccPreCheck(t *testing.T) {
	t.Helper()
	if os.Getenv("SEERR_URL") == "" || os.Getenv("SEERR_API_KEY") == "" {
		t.Fatal("SEERR_URL and SEERR_API_KEY must be set for acceptance tests")
	}
}
