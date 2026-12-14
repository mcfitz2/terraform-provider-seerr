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

const plexSettingsID = "plex"

var plexFields = []field{
	{Attr: "ip", JSON: "ip", Kind: kString, Required: true, Desc: "Hostname or IP of the Plex server (for example a plex.direct name)."},
	{Attr: "port", JSON: "port", Kind: kInt, Required: true, Desc: "Plex port, normally 32400."},
	{Attr: "use_ssl", JSON: "useSsl", Kind: kBool, Desc: "Connect with HTTPS."},
	{Attr: "web_app_url", JSON: "webAppUrl", Kind: kString, Desc: "Optional Plex web app URL for links."},
	{Attr: "name", JSON: "name", Kind: kString, ReadOnly: true, Desc: "Server name Seerr read from Plex."},
	{Attr: "machine_id", JSON: "machineId", Kind: kString, ReadOnly: true, Desc: "Plex machine identifier Seerr read from Plex."},
}

// plexSettingsResource manages the singleton /settings/plex object.
type plexSettingsResource struct {
	client *client.Client
}

var (
	_ resource.Resource                = &plexSettingsResource{}
	_ resource.ResourceWithConfigure   = &plexSettingsResource{}
	_ resource.ResourceWithImportState = &plexSettingsResource{}
)

func newPlexSettingsResource() resource.Resource { return &plexSettingsResource{} }

func (r *plexSettingsResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_plex_settings"
}

func (r *plexSettingsResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	attrs := buildAttributes(plexFields)
	attrs["id"] = schema.StringAttribute{
		Computed:      true,
		Description:   "Always \"plex\".",
		PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
	}
	resp.Schema = schema.Schema{
		Description: "The Plex server connection in Seerr (Settings > Plex). Singleton: there is one per Seerr instance. " +
			"Seerr checks the connection with the admin user's Plex token on every save and rejects the change if Plex does not answer. " +
			"Destroying this resource only removes it from state; Seerr keeps its settings. Libraries are not managed.",
		Attributes: attrs,
	}
}

func (r *plexSettingsResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *plexSettingsResource) write(ctx context.Context, plan attrGetter, state attrSetter) error {
	vals, diags := planToJSON(ctx, plan, plexFields)
	if diags.HasError() {
		return fmt.Errorf("%v", diags)
	}
	// Seerr does Object.assign(settings.plex, body): keys not sent are kept.
	var out map[string]any
	if err := r.client.Do(ctx, http.MethodPost, "/settings/plex", vals, &out); err != nil {
		return err
	}
	return r.store(ctx, state, out)
}

func (r *plexSettingsResource) store(ctx context.Context, state attrSetter, obj map[string]any) error {
	if d := state.SetAttribute(ctx, path.Root("id"), types.StringValue(plexSettingsID)); d.HasError() {
		return fmt.Errorf("%v", d)
	}
	if d := jsonToState(ctx, state, plexFields, obj); d.HasError() {
		return fmt.Errorf("%v", d)
	}
	return nil
}

func (r *plexSettingsResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	if err := r.write(ctx, req.Plan, &resp.State); err != nil {
		resp.Diagnostics.AddError("Write Plex settings failed", err.Error())
	}
}

func (r *plexSettingsResource) Read(ctx context.Context, _ resource.ReadRequest, resp *resource.ReadResponse) {
	var obj map[string]any
	if err := r.client.Do(ctx, http.MethodGet, "/settings/plex", nil, &obj); err != nil {
		resp.Diagnostics.AddError("Read Plex settings failed", err.Error())
		return
	}
	if err := r.store(ctx, &resp.State, obj); err != nil {
		resp.Diagnostics.AddError("Read Plex settings failed", err.Error())
	}
}

func (r *plexSettingsResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	if err := r.write(ctx, req.Plan, &resp.State); err != nil {
		resp.Diagnostics.AddError("Write Plex settings failed", err.Error())
	}
}

func (r *plexSettingsResource) Delete(_ context.Context, _ resource.DeleteRequest, _ *resource.DeleteResponse) {
	// Seerr has no "unset Plex" call; leave the settings in place.
}

func (r *plexSettingsResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	if req.ID != plexSettingsID {
		resp.Diagnostics.AddError("Invalid import ID", fmt.Sprintf("use %q", plexSettingsID))
		return
	}
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
