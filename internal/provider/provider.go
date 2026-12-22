// Package provider implements the Seerr Terraform/OpenTofu provider.
package provider

import (
	"context"
	"os"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/mcfitz2/terraform-provider-seerr/internal/client"
)

var _ provider.Provider = &seerrProvider{}

type seerrProvider struct {
	version string
}

type providerModel struct {
	URL    types.String `tfsdk:"url"`
	APIKey types.String `tfsdk:"api_key"`
}

// New returns a provider factory.
func New(version string) func() provider.Provider {
	return func() provider.Provider { return &seerrProvider{version: version} }
}

func (p *seerrProvider) Metadata(_ context.Context, _ provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "seerr"
	resp.Version = p.version
}

func (p *seerrProvider) Schema(_ context.Context, _ provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manage the settings of a Seerr (Overseerr/Jellyseerr) instance through its /api/v1 API.",
		Attributes: map[string]schema.Attribute{
			"url": schema.StringAttribute{
				Optional:    true,
				Description: "Seerr root URL, for example http://seerr.seerr.svc.cluster.local:5055. Without /api/v1. Can also be set with SEERR_URL.",
			},
			"api_key": schema.StringAttribute{
				Optional:    true,
				Sensitive:   true,
				Description: "Seerr API key (Settings > General). Can also be set with SEERR_API_KEY.",
			},
		},
	}
}

func (p *seerrProvider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	var cfg providerModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() {
		return
	}
	url := os.Getenv("SEERR_URL")
	if !cfg.URL.IsNull() && !cfg.URL.IsUnknown() {
		url = cfg.URL.ValueString()
	}
	key := os.Getenv("SEERR_API_KEY")
	if !cfg.APIKey.IsNull() && !cfg.APIKey.IsUnknown() {
		key = cfg.APIKey.ValueString()
	}
	if url == "" {
		resp.Diagnostics.AddAttributeError(path.Root("url"), "Missing Seerr URL", "Set url in the provider block or SEERR_URL.")
	}
	if key == "" {
		resp.Diagnostics.AddAttributeError(path.Root("api_key"), "Missing Seerr API key", "Set api_key in the provider block or SEERR_API_KEY.")
	}
	if resp.Diagnostics.HasError() {
		return
	}
	c := client.New(url, key)
	resp.ResourceData = c
	resp.DataSourceData = c
}

func (p *seerrProvider) Resources(_ context.Context) []func() resource.Resource {
	return []func() resource.Resource{
		newRadarrServerResource,
		newSonarrServerResource,
		newPlexSettingsResource,
		newMainSettingsResource,
		newPushoverResource,
	}
}

func (p *seerrProvider) DataSources(_ context.Context) []func() datasource.DataSource {
	return nil
}
