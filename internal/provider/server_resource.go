package provider

import (
	"context"
	"fmt"
	"net/http"
	"strconv"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/mcfitz2/terraform-provider-seerr/internal/client"
)

// commonServerFields are the DVRSettings keys shared by Radarr and Sonarr
// entries (server/lib/settings/index.ts in Seerr).
var commonServerFields = []field{
	{Attr: "name", JSON: "name", Kind: kString, Required: true, Desc: "Display name of the server in Seerr."},
	{Attr: "hostname", JSON: "hostname", Kind: kString, Required: true, Desc: "Hostname or IP Seerr uses to reach the server."},
	{Attr: "port", JSON: "port", Kind: kInt, Required: true, Desc: "TCP port."},
	{Attr: "api_key", JSON: "apiKey", Kind: kString, Required: true, Sensitive: true, Desc: "API key of the Radarr/Sonarr instance."},
	{Attr: "use_ssl", JSON: "useSsl", Kind: kBool, Desc: "Connect with HTTPS."},
	{Attr: "base_url", JSON: "baseUrl", Kind: kString, Desc: "URL base of the server, for example /sonarr. Empty for none."},
	{Attr: "external_url", JSON: "externalUrl", Kind: kString, Desc: "URL users open from Seerr links."},
	{Attr: "active_profile_id", JSON: "activeProfileId", Kind: kInt, Required: true, Desc: "Quality profile ID for requests."},
	{Attr: "active_profile_name", JSON: "activeProfileName", Kind: kString, Required: true, Desc: "Quality profile name (Seerr stores it next to the ID)."},
	{Attr: "active_directory", JSON: "activeDirectory", Kind: kString, Required: true, Desc: "Root folder path for requests."},
	{Attr: "tags", JSON: "tags", Kind: kIntList, Desc: "Tag IDs applied to requests."},
	{Attr: "is_4k", JSON: "is4k", Kind: kBool, Desc: "This is the 4K server."},
	{Attr: "is_default", JSON: "isDefault", Kind: kBool, Desc: "Default server for its is_4k class. Setting it clears is_default on the other servers of the same class."},
	{Attr: "sync_enabled", JSON: "syncEnabled", Kind: kBool, Desc: "Enable scanning (sync) of this server."},
	{Attr: "prevent_search", JSON: "preventSearch", Kind: kBool, Desc: "Do not trigger a search when a request is approved."},
	{Attr: "tag_requests", JSON: "tagRequests", Kind: kBool, Desc: "Tag requests with the requesting user."},
	{Attr: "override_rule", JSON: "overrideRule", Kind: kIntList, Desc: "Override rule IDs."},
}

var radarrServerFields = append(append([]field{}, commonServerFields...),
	field{Attr: "minimum_availability", JSON: "minimumAvailability", Kind: kString, Desc: "announced, inCinemas or released."},
)

var sonarrServerFields = append(append([]field{}, commonServerFields...),
	field{Attr: "series_type", JSON: "seriesType", Kind: kString, Desc: "standard, daily or anime."},
	field{Attr: "anime_series_type", JSON: "animeSeriesType", Kind: kString, Desc: "standard, daily or anime."},
	field{Attr: "active_language_profile_id", JSON: "activeLanguageProfileId", Kind: kInt, Desc: "Language profile ID (Sonarr v3 only)."},
	field{Attr: "active_anime_profile_id", JSON: "activeAnimeProfileId", Kind: kInt, Desc: "Quality profile ID for anime."},
	field{Attr: "active_anime_profile_name", JSON: "activeAnimeProfileName", Kind: kString, Desc: "Quality profile name for anime."},
	field{Attr: "active_anime_directory", JSON: "activeAnimeDirectory", Kind: kString, Desc: "Root folder for anime."},
	field{Attr: "active_anime_language_profile_id", JSON: "activeAnimeLanguageProfileId", Kind: kInt, Desc: "Language profile ID for anime (Sonarr v3 only)."},
	field{Attr: "anime_tags", JSON: "animeTags", Kind: kIntList, Desc: "Tag IDs applied to anime requests."},
	field{Attr: "enable_season_folders", JSON: "enableSeasonFolders", Kind: kBool, Desc: "Use season folders."},
	field{Attr: "monitor_new_items", JSON: "monitorNewItems", Kind: kString, Desc: "all or none."},
)

// Values Seerr's own UI sends for a new server, used on create for optional
// fields left out of the configuration.
var commonServerDefaults = map[string]any{
	"useSsl":        false,
	"baseUrl":       "",
	"externalUrl":   "",
	"tags":          []int64{},
	"is4k":          false,
	"isDefault":     false,
	"syncEnabled":   false,
	"preventSearch": false,
	"tagRequests":   false,
}

func radarrDefaults() map[string]any {
	m := copyMap(commonServerDefaults)
	m["minimumAvailability"] = "released"
	return m
}

func sonarrDefaults() map[string]any {
	m := copyMap(commonServerDefaults)
	m["seriesType"] = "standard"
	m["animeSeriesType"] = "standard"
	m["animeTags"] = []int64{}
	m["enableSeasonFolders"] = false
	m["monitorNewItems"] = "all"
	return m
}

func copyMap(m map[string]any) map[string]any {
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

// serverResource manages one entry of /settings/radarr or /settings/sonarr.
type serverResource struct {
	client   *client.Client
	kind     string // radarr or sonarr
	label    string // Radarr or Sonarr
	fields   []field
	defaults func() map[string]any
}

var (
	_ resource.Resource                = &serverResource{}
	_ resource.ResourceWithConfigure   = &serverResource{}
	_ resource.ResourceWithImportState = &serverResource{}
)

func newRadarrServerResource() resource.Resource {
	return &serverResource{kind: "radarr", label: "Radarr", fields: radarrServerFields, defaults: radarrDefaults}
}

func newSonarrServerResource() resource.Resource {
	return &serverResource{kind: "sonarr", label: "Sonarr", fields: sonarrServerFields, defaults: sonarrDefaults}
}

func (r *serverResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_" + r.kind + "_server"
}

func (r *serverResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	attrs := buildAttributes(r.fields)
	attrs["id"] = schema.StringAttribute{
		Computed:      true,
		Description:   "Seerr's numeric ID of the entry. Import with this ID.",
		PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
	}
	resp.Schema = schema.Schema{
		Description: fmt.Sprintf("A %s server entry in Seerr (Settings > Services). Optional attributes left out of the configuration keep the value Seerr already has.", r.label),
		Attributes:  attrs,
	}
}

func (r *serverResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *serverResource) endpoint() string { return "/settings/" + r.kind }

// find returns the raw entry with the given ID, or nil if there is none.
func (r *serverResource) find(ctx context.Context, id int64) (map[string]any, error) {
	var list []map[string]any
	if err := r.client.Do(ctx, http.MethodGet, r.endpoint(), nil, &list); err != nil {
		return nil, err
	}
	for _, e := range list {
		eid, err := toInt64(e["id"])
		if err == nil && eid == id {
			return e, nil
		}
	}
	return nil, nil
}

func (r *serverResource) setState(ctx context.Context, state attrSetter, obj map[string]any) error {
	id, err := toInt64(obj["id"])
	if err != nil {
		return fmt.Errorf("entry has no numeric id: %w", err)
	}
	if d := state.SetAttribute(ctx, path.Root("id"), types.StringValue(strconv.FormatInt(id, 10))); d.HasError() {
		return fmt.Errorf("set id: %v", d)
	}
	if d := jsonToState(ctx, state, r.fields, obj); d.HasError() {
		return fmt.Errorf("set state: %v", d)
	}
	return nil
}

func (r *serverResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	vals, diags := planToJSON(ctx, req.Plan, r.fields)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	body := r.defaults()
	for k, v := range vals {
		body[k] = v
	}
	var created map[string]any
	if err := r.client.Do(ctx, http.MethodPost, r.endpoint(), body, &created); err != nil {
		resp.Diagnostics.AddError("Create "+r.label+" server failed", err.Error())
		return
	}
	if err := r.setState(ctx, &resp.State, created); err != nil {
		resp.Diagnostics.AddError("Create "+r.label+" server failed", err.Error())
	}
}

func (r *serverResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var idStr types.String
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("id"), &idStr)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id, err := strconv.ParseInt(idStr.ValueString(), 10, 64)
	if err != nil {
		resp.Diagnostics.AddError("Invalid ID", err.Error())
		return
	}
	obj, err := r.find(ctx, id)
	if err != nil {
		resp.Diagnostics.AddError("Read "+r.label+" server failed", err.Error())
		return
	}
	if obj == nil {
		resp.State.RemoveResource(ctx)
		return
	}
	if err := r.setState(ctx, &resp.State, obj); err != nil {
		resp.Diagnostics.AddError("Read "+r.label+" server failed", err.Error())
	}
}

func (r *serverResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var idStr types.String
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("id"), &idStr)...)
	vals, diags := planToJSON(ctx, req.Plan, r.fields)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	id, err := strconv.ParseInt(idStr.ValueString(), 10, 64)
	if err != nil {
		resp.Diagnostics.AddError("Invalid ID", err.Error())
		return
	}
	// Seerr's PUT replaces the whole entry, so start from what it has now:
	// keys this provider does not model survive the update.
	current, err := r.find(ctx, id)
	if err != nil {
		resp.Diagnostics.AddError("Update "+r.label+" server failed", err.Error())
		return
	}
	if current == nil {
		resp.Diagnostics.AddError("Update "+r.label+" server failed", fmt.Sprintf("entry %d no longer exists in Seerr", id))
		return
	}
	delete(current, "id")
	for k, v := range vals {
		current[k] = v
	}
	var updated map[string]any
	if err := r.client.Do(ctx, http.MethodPut, fmt.Sprintf("%s/%d", r.endpoint(), id), current, &updated); err != nil {
		resp.Diagnostics.AddError("Update "+r.label+" server failed", err.Error())
		return
	}
	if err := r.setState(ctx, &resp.State, updated); err != nil {
		resp.Diagnostics.AddError("Update "+r.label+" server failed", err.Error())
	}
}

func (r *serverResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var idStr types.String
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("id"), &idStr)...)
	if resp.Diagnostics.HasError() {
		return
	}
	err := r.client.Do(ctx, http.MethodDelete, r.endpoint()+"/"+idStr.ValueString(), nil, nil)
	if err != nil && !client.IsNotFound(err) {
		resp.Diagnostics.AddError("Delete "+r.label+" server failed", err.Error())
	}
}

func (r *serverResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	if _, err := strconv.ParseInt(req.ID, 10, 64); err != nil {
		resp.Diagnostics.AddError("Invalid import ID", fmt.Sprintf("expected the numeric Seerr entry ID (GET /api/v1/settings/%s), got %q", r.kind, req.ID))
		return
	}
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
