package provider

import (
	"context"
	"fmt"
	"net/http"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/mcfitz2/terraform-provider-seerr/internal/client"
)

// singletonResource manages one Seerr settings object that has a GET and a
// POST on the same path. A write reads the object first, sets the configured
// keys on it and posts the whole object back, so it works both where Seerr
// merges the body (main settings) and where it replaces the object
// (notification agents). Field JSON keys may be dotted for nested values.
type singletonResource struct {
	client   *client.Client
	typeName string // suffix after "seerr_"
	id       string
	apiPath  string
	label    string
	desc     string
	fields   []field
	readOnly []string // top-level keys Seerr returns but refuses on POST
}

var (
	_ resource.Resource                = &singletonResource{}
	_ resource.ResourceWithConfigure   = &singletonResource{}
	_ resource.ResourceWithImportState = &singletonResource{}
)

func (r *singletonResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_" + r.typeName
}

func (r *singletonResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	attrs := buildAttributes(r.fields)
	attrs["id"] = schema.StringAttribute{
		Computed:      true,
		Description:   fmt.Sprintf("Always %q.", r.id),
		PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
	}
	resp.Schema = schema.Schema{Description: r.desc, Attributes: attrs}
}

func (r *singletonResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	c, ok := req.ProviderData.(*client.Client)
	if !ok {
		resp.Diagnostics.AddError("Unexpected provider data", fmt.Sprintf("got %T", req.ProviderData))
		return
	}
	r.client = c
}

func (r *singletonResource) write(ctx context.Context, plan attrGetter, state attrSetter) error {
	vals, diags := planToJSON(ctx, plan, r.fields)
	if diags.HasError() {
		return fmt.Errorf("%v", diags)
	}
	var obj map[string]any
	if err := r.client.Do(ctx, http.MethodGet, r.apiPath, nil, &obj); err != nil {
		return err
	}
	if obj == nil {
		obj = map[string]any{}
	}
	for _, k := range r.readOnly {
		delete(obj, k)
	}
	for k, v := range vals {
		assign(obj, k, v)
	}
	var out map[string]any
	if err := r.client.Do(ctx, http.MethodPost, r.apiPath, obj, &out); err != nil {
		return err
	}
	return r.store(ctx, state, out)
}

func (r *singletonResource) store(ctx context.Context, state attrSetter, obj map[string]any) error {
	if d := state.SetAttribute(ctx, path.Root("id"), types.StringValue(r.id)); d.HasError() {
		return fmt.Errorf("%v", d)
	}
	if d := jsonToState(ctx, state, r.fields, obj); d.HasError() {
		return fmt.Errorf("%v", d)
	}
	return nil
}

func (r *singletonResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	if err := r.write(ctx, req.Plan, &resp.State); err != nil {
		resp.Diagnostics.AddError("Write "+r.label+" failed", err.Error())
	}
}

func (r *singletonResource) Read(ctx context.Context, _ resource.ReadRequest, resp *resource.ReadResponse) {
	var obj map[string]any
	if err := r.client.Do(ctx, http.MethodGet, r.apiPath, nil, &obj); err != nil {
		resp.Diagnostics.AddError("Read "+r.label+" failed", err.Error())
		return
	}
	if err := r.store(ctx, &resp.State, obj); err != nil {
		resp.Diagnostics.AddError("Read "+r.label+" failed", err.Error())
	}
}

func (r *singletonResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	if err := r.write(ctx, req.Plan, &resp.State); err != nil {
		resp.Diagnostics.AddError("Write "+r.label+" failed", err.Error())
	}
}

func (r *singletonResource) Delete(_ context.Context, _ resource.DeleteRequest, _ *resource.DeleteResponse) {
	// Settings cannot be unset; destroy only forgets the resource.
}

func (r *singletonResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	if req.ID != r.id {
		resp.Diagnostics.AddError("Invalid import ID", fmt.Sprintf("use %q", r.id))
		return
	}
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

var mainFields = []field{
	{Attr: "application_title", JSON: "applicationTitle", Kind: kString, Desc: "Name shown in the UI and in notifications."},
	{Attr: "application_url", JSON: "applicationUrl", Kind: kString, Desc: "Public URL of Seerr, used in notification links. Empty for none."},
	{Attr: "cache_images", JSON: "cacheImages", Kind: kBool, Desc: "Cache TMDB images locally."},
	{Attr: "default_permissions", JSON: "defaultPermissions", Kind: kInt, Desc: "Permission bitmask given to new users (32 is Request)."},
	{Attr: "movie_quota_limit", JSON: "defaultQuotas.movie.quotaLimit", Kind: kInt, Desc: "Default movie request limit per user. Null for unlimited."},
	{Attr: "movie_quota_days", JSON: "defaultQuotas.movie.quotaDays", Kind: kInt, Desc: "Days the movie request limit covers. Null for unlimited."},
	{Attr: "tv_quota_limit", JSON: "defaultQuotas.tv.quotaLimit", Kind: kInt, Desc: "Default season request limit per user. Null for unlimited."},
	{Attr: "tv_quota_days", JSON: "defaultQuotas.tv.quotaDays", Kind: kInt, Desc: "Days the season request limit covers. Null for unlimited."},
	{Attr: "hide_available", JSON: "hideAvailable", Kind: kBool, Desc: "Hide available media from discovery pages."},
	{Attr: "hide_blocklisted", JSON: "hideBlocklisted", Kind: kBool, Desc: "Hide blocklisted media from discovery pages."},
	{Attr: "local_login", JSON: "localLogin", Kind: kBool, Desc: "Allow sign-in with a local email and password."},
	{Attr: "media_server_login", JSON: "mediaServerLogin", Kind: kBool, Desc: "Allow sign-in with the media server account."},
	{Attr: "new_plex_login", JSON: "newPlexLogin", Kind: kBool, Desc: "Let Plex users who have not been imported sign in."},
	{Attr: "discover_region", JSON: "discoverRegion", Kind: kString, Desc: "Region code for discovery, for example US. Empty for all."},
	{Attr: "streaming_region", JSON: "streamingRegion", Kind: kString, Desc: "Region code for streaming providers, for example US."},
	{Attr: "original_language", JSON: "originalLanguage", Kind: kString, Desc: "Language codes to filter discovery by, separated by |. Empty for all."},
	{Attr: "blocklist_region", JSON: "blocklistRegion", Kind: kString, Desc: "Region code used by the blocklist. Empty for none."},
	{Attr: "blocklist_language", JSON: "blocklistLanguage", Kind: kString, Desc: "Language codes used by the blocklist. Empty for none."},
	{Attr: "blocklisted_tags", JSON: "blocklistedTags", Kind: kString, Desc: "TMDB keyword ids to blocklist, separated by commas. Empty for none."},
	{Attr: "blocklisted_tags_limit", JSON: "blocklistedTagsLimit", Kind: kInt, Desc: "Number of pages the tag blocklist job processes."},
	{Attr: "partial_requests_enabled", JSON: "partialRequestsEnabled", Kind: kBool, Desc: "Allow requests for some seasons of a series."},
	{Attr: "enable_special_episodes", JSON: "enableSpecialEpisodes", Kind: kBool, Desc: "Allow requests for specials (season 0)."},
	{Attr: "locale", JSON: "locale", Kind: kString, Desc: "Default UI language, for example en."},
	{Attr: "youtube_url", JSON: "youtubeUrl", Kind: kString, Desc: "YouTube base URL for trailers. Empty for the default."},
	{Attr: "version_check", JSON: "versionCheck", Kind: kBool, Desc: "Check for new Seerr versions."},
	{Attr: "media_server_type", JSON: "mediaServerType", Kind: kInt, ReadOnly: true, Desc: "Media server type Seerr was set up with (1 Plex, 2 Jellyfin, 3 Emby). Read only."},
}

func newMainSettingsResource() resource.Resource {
	return &singletonResource{
		typeName: "main_settings", id: "main", apiPath: "/settings/main", label: "main settings", fields: mainFields,
		readOnly: []string{"apiKey"},
		desc: "Seerr's general settings (Settings > General and Settings > Users). Singleton. Optional attributes left out of the configuration keep the value Seerr already has. " +
			"The API key and the media server type are not managed. Destroying this resource only removes it from state.",
	}
}

var pushoverFields = []field{
	{Attr: "enabled", JSON: "enabled", Kind: kBool, Desc: "Send notifications with Pushover."},
	{Attr: "embed_poster", JSON: "embedPoster", Kind: kBool, Desc: "Attach the poster image."},
	{Attr: "types", JSON: "types", Kind: kInt, Desc: "Bitmask of the notification types to send (for example 2 media pending, 4 approved, 8 available, 16 failed, 128 declined, 256 auto-approved, 2048 issue resolved)."},
	{Attr: "access_token", JSON: "options.accessToken", Kind: kString, Required: true, Sensitive: true, Desc: "Pushover application API token."},
	{Attr: "user_token", JSON: "options.userToken", Kind: kString, Required: true, Sensitive: true, Desc: "Pushover user or group key."},
	{Attr: "sound", JSON: "options.sound", Kind: kString, Desc: "Pushover sound name. Empty for the device default."},
}

func newPushoverResource() resource.Resource {
	return &singletonResource{
		typeName: "notification_pushover", id: "pushover", apiPath: "/settings/notifications/pushover", label: "Pushover settings", fields: pushoverFields,
		desc: "Seerr's Pushover notification agent (Settings > Notifications > Pushover). Singleton. Optional attributes left out of the configuration keep the value Seerr already has. " +
			"Seerr returns the tokens in clear text, so a changed token shows as drift. Destroying this resource only removes it from state; it does not turn the agent off.",
	}
}
