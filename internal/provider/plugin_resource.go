package provider

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/nicola-preda/terraform-provider-artifact-keeper/internal/client"
)

var (
	_ resource.Resource                = (*pluginResource)(nil)
	_ resource.ResourceWithConfigure   = (*pluginResource)(nil)
	_ resource.ResourceWithImportState = (*pluginResource)(nil)
	_ resource.ResourceWithModifyPlan  = (*pluginResource)(nil)
)

func NewPluginResource() resource.Resource { return &pluginResource{} }

type pluginResource struct {
	client *client.Client
}

// A WASM plugin installed from a git source or an uploaded zip. The install
// source and format_key aren't returned on read, so they're carried in state
// rather than refreshed.
type pluginResourceModel struct {
	ID            types.String `tfsdk:"id"`
	SourceGitURL  types.String `tfsdk:"source_git_url"`
	SourceGitRef  types.String `tfsdk:"source_git_ref"`
	SourceZip     types.String `tfsdk:"source_zip"`
	SourceZipHash types.String `tfsdk:"source_zip_hash"`
	Enabled       types.Bool   `tfsdk:"enabled"`
	Config        types.String `tfsdk:"config"`
	Name          types.String `tfsdk:"name"`
	Version       types.String `tfsdk:"version"`
	DisplayName   types.String `tfsdk:"display_name"`
	Description   types.String `tfsdk:"description"`
	Author        types.String `tfsdk:"author"`
	Homepage      types.String `tfsdk:"homepage"`
	PluginType    types.String `tfsdk:"plugin_type"`
	FormatKey     types.String `tfsdk:"format_key"`
	Status        types.String `tfsdk:"status"`
	ConfigSchema  types.String `tfsdk:"config_schema"`
	InstalledAt   types.String `tfsdk:"installed_at"`
	EnabledAt     types.String `tfsdk:"enabled_at"`
}

func (r *pluginResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_plugin"
}

func (r *pluginResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Installs a WASM plugin from a git repository or a zip package and manages its enabled state and configuration. The backend does not return the install source on read, so changing `source_git_url`, `source_git_ref` or the zip's content forces a reinstall. A configuration change takes effect without a reload.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Plugin UUID.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"source_git_url": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "Git repository URL to install the plugin from. Exactly one of `source_git_url` and `source_zip` is required. Changing this forces a new resource.",
				Validators:          []validator.String{stringvalidator.ExactlyOneOf(path.MatchRoot("source_zip"))},
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"source_zip": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "Local path of a plugin package to upload: a zip holding `plugin.toml` and `plugin.wasm`, bounded by the server's `MAX_UPLOAD_SIZE`. A relative path resolves against the working directory, use `path.module`. Moving the file is not a change, a change of its content (`source_zip_hash`) forces a new resource.",
				Validators:          []validator.String{stringvalidator.ConflictsWith(path.MatchRoot("source_git_ref"))},
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplaceIf(zipSourceToggled, "Switching between a git and a zip source forces a new resource.", "Switching between a git and a zip source forces a new resource.")},
			},
			"source_zip_hash": schema.StringAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "Hex SHA-256 of the `source_zip` file. Left unset the provider hashes the file on every plan, so the file must be readable wherever you plan. Set it (`filesha256(...)`) to plan without the file, the upload is then checked against it. A change forces a new resource.",
			},
			"source_git_ref": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "Git ref (tag, branch, or commit) to install. Defaults to the repository default branch. Changing this forces a new resource.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"enabled": schema.BoolAttribute{
				Required:            true,
				MarkdownDescription: "Whether the plugin is enabled (active). Set to `false` to install but keep the plugin disabled.",
			},
			"config": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "Plugin configuration as a JSON object string (use `jsonencode(...)`). Omit to leave the plugin's config unmanaged.",
			},
			"name":         schema.StringAttribute{Computed: true, MarkdownDescription: "Plugin name."},
			"version":      schema.StringAttribute{Computed: true, MarkdownDescription: "Installed plugin version."},
			"display_name": schema.StringAttribute{Computed: true, MarkdownDescription: "Human-readable plugin name."},
			"description":  schema.StringAttribute{Computed: true, MarkdownDescription: "Plugin description, if any."},
			"author":       schema.StringAttribute{Computed: true, MarkdownDescription: "Plugin author, if declared."},
			"homepage":     schema.StringAttribute{Computed: true, MarkdownDescription: "Plugin homepage, if declared."},
			"plugin_type":  schema.StringAttribute{Computed: true, MarkdownDescription: "Plugin type (e.g. `format`, `validator`)."},
			"format_key": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Format key the plugin registers, if it is a format plugin. Known only at install time.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"status":        schema.StringAttribute{Computed: true, MarkdownDescription: "Backend plugin status (`active`, `disabled`, `error`)."},
			"config_schema": schema.StringAttribute{Computed: true, MarkdownDescription: "The plugin's declared config JSON schema, if any."},
			"installed_at":  schema.StringAttribute{Computed: true, MarkdownDescription: "When the plugin was installed (RFC 3339)."},
			"enabled_at":    schema.StringAttribute{Computed: true, MarkdownDescription: "When the plugin was last enabled (RFC 3339), if ever."},
		},
	}
}

func (r *pluginResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	c, ok := req.ProviderData.(*client.Client)
	if !ok {
		resp.Diagnostics.AddError("Unexpected provider data type", fmt.Sprintf("Expected *client.Client, got %T. This is a provider bug.", req.ProviderData))
		return
	}
	r.client = c
}

func (r *pluginResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan pluginResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var inst *client.PluginInstall
	var err error
	if !plan.SourceZip.IsNull() {
		zip, sum, rerr := readPluginZip(plan.SourceZip.ValueString())
		if rerr != nil {
			resp.Diagnostics.AddAttributeError(path.Root("source_zip"), "Error reading plugin zip", rerr.Error())
			return
		}
		if !plan.SourceZipHash.IsUnknown() && plan.SourceZipHash.ValueString() != sum {
			resp.Diagnostics.AddAttributeError(path.Root("source_zip_hash"), "Plugin zip does not match source_zip_hash", fmt.Sprintf("%s hashes to %s, the plan expects %s. Plan again after changing the file.", plan.SourceZip.ValueString(), sum, plan.SourceZipHash.ValueString()))
			return
		}
		plan.SourceZipHash = types.StringValue(sum)
		inst, err = r.client.InstallPluginFromZip(ctx, filepath.Base(plan.SourceZip.ValueString()), zip)
	} else {
		var ref *string
		if !plan.SourceGitRef.IsNull() && !plan.SourceGitRef.IsUnknown() {
			v := plan.SourceGitRef.ValueString()
			ref = &v
		}
		plan.SourceZipHash = types.StringNull()
		inst, err = r.client.InstallPluginFromGit(ctx, plan.SourceGitURL.ValueString(), ref)
	}
	if err != nil {
		resp.Diagnostics.AddError("Error installing plugin", err.Error())
		return
	}
	id := inst.PluginID

	// Reconcile enabled state to the desired value (install may leave the
	// plugin either active or disabled depending on the backend).
	cur, err := r.client.GetPlugin(ctx, id)
	if err != nil {
		resp.Diagnostics.AddError("Error reading plugin after install", err.Error())
		return
	}
	if pluginStatusEnabled(cur.Status) != plan.Enabled.ValueBool() {
		if err := r.client.SetPluginEnabled(ctx, id, plan.Enabled.ValueBool()); err != nil {
			resp.Diagnostics.AddError("Error setting plugin enabled state", err.Error())
			return
		}
	}

	// Apply config only when the user manages it.
	if !plan.Config.IsNull() {
		canon, err := normalizePluginJSON(plan.Config.ValueString())
		if err != nil {
			resp.Diagnostics.AddError("Invalid plugin config", fmt.Sprintf("config must be a JSON object string: %s", err.Error()))
			return
		}
		if err := r.client.UpdatePluginConfig(ctx, id, json.RawMessage(canon)); err != nil {
			resp.Diagnostics.AddError("Error setting plugin config", err.Error())
			return
		}
	}

	p, err := r.client.GetPlugin(ctx, id)
	if err != nil {
		resp.Diagnostics.AddError("Error reading plugin after install", err.Error())
		return
	}

	// Server-owned fields from the read; author-supplied ones (source, enabled,
	// config) stay from the plan so the applied state matches it.
	state := plan
	applyPluginServerFields(&state, p)
	state.FormatKey = types.StringValue(inst.FormatKey)
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}

func (r *pluginResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state pluginResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	p, err := r.client.GetPlugin(ctx, state.ID.ValueString())
	if err != nil {
		if client.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Error reading plugin", err.Error())
		return
	}

	applyPluginServerFields(&state, p)
	// Drift detection for the enabled flag comes from the live status.
	state.Enabled = types.BoolValue(pluginStatusEnabled(p.Status))

	// Only reconcile config when it is managed; leave it null otherwise so an
	// unmanaged server default never shows up as a diff.
	if !state.Config.IsNull() {
		cfg, err := r.client.GetPluginConfig(ctx, state.ID.ValueString())
		if err != nil {
			resp.Diagnostics.AddError("Error reading plugin config", err.Error())
			return
		}
		remote := string(cfg)
		if remote == "" {
			remote = "{}"
		}
		// Preserve the author's formatting when semantically equal; otherwise
		// surface the remote value so drift is visible.
		if !pluginJSONEqual(state.Config.ValueString(), remote) {
			if canon, err := normalizePluginJSON(remote); err == nil {
				state.Config = types.StringValue(canon)
			} else {
				state.Config = types.StringValue(remote)
			}
		}
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}

func (r *pluginResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state pluginResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id := state.ID.ValueString()

	if !plan.Enabled.Equal(state.Enabled) {
		if err := r.client.SetPluginEnabled(ctx, id, plan.Enabled.ValueBool()); err != nil {
			resp.Diagnostics.AddError("Error setting plugin enabled state", err.Error())
			return
		}
	}

	if !plan.Config.Equal(state.Config) {
		if plan.Config.IsNull() {
			// Unmanaging config: reset to an empty object rather than leaving
			// the last-applied config silently in place.
			if err := r.client.UpdatePluginConfig(ctx, id, json.RawMessage("{}")); err != nil {
				resp.Diagnostics.AddError("Error clearing plugin config", err.Error())
				return
			}
		} else {
			canon, err := normalizePluginJSON(plan.Config.ValueString())
			if err != nil {
				resp.Diagnostics.AddError("Invalid plugin config", fmt.Sprintf("config must be a JSON object string: %s", err.Error()))
				return
			}
			if err := r.client.UpdatePluginConfig(ctx, id, json.RawMessage(canon)); err != nil {
				resp.Diagnostics.AddError("Error setting plugin config", err.Error())
				return
			}
		}
	}

	p, err := r.client.GetPlugin(ctx, id)
	if err != nil {
		resp.Diagnostics.AddError("Error reading plugin after update", err.Error())
		return
	}

	newState := plan
	newState.ID = state.ID
	newState.FormatKey = state.FormatKey
	if newState.SourceZipHash.IsUnknown() {
		newState.SourceZipHash = state.SourceZipHash
	}
	applyPluginServerFields(&newState, p)
	resp.Diagnostics.Append(resp.State.Set(ctx, newState)...)
}

func (r *pluginResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state pluginResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.UninstallPlugin(ctx, state.ID.ValueString()); err != nil {
		if client.IsNotFound(err) {
			return
		}
		resp.Diagnostics.AddError("Error uninstalling plugin", err.Error())
	}
}

// ImportState brings in an installed plugin by UUID. The install source
// (source_git_url/ref) and format_key are not returned by the API, so they must
// be supplied in configuration; a plan after import will reconcile them.
func (r *pluginResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

// applyPluginServerFields sets the server-owned, read-only fields from a GET
// response, leaving author-supplied fields (source, enabled, config) untouched.
func applyPluginServerFields(m *pluginResourceModel, p *client.Plugin) {
	m.ID = types.StringValue(p.ID)
	m.Name = types.StringValue(p.Name)
	m.Version = types.StringValue(p.Version)
	m.DisplayName = types.StringValue(p.DisplayName)
	m.Description = stringPointerValue(p.Description)
	m.Author = stringPointerValue(p.Author)
	m.Homepage = stringPointerValue(p.Homepage)
	m.PluginType = types.StringValue(p.PluginType)
	m.Status = types.StringValue(p.Status)
	if len(p.ConfigSchema) == 0 || string(p.ConfigSchema) == "null" {
		m.ConfigSchema = types.StringNull()
	} else {
		m.ConfigSchema = types.StringValue(string(p.ConfigSchema))
	}
	m.InstalledAt = types.StringValue(p.InstalledAt)
	m.EnabledAt = stringPointerValue(p.EnabledAt)
}

func pluginStatusEnabled(status string) bool { return status == "active" }

// zipSourceToggled replaces a plugin that moves between a git and a zip source
func zipSourceToggled(_ context.Context, req planmodifier.StringRequest, resp *stringplanmodifier.RequiresReplaceIfFuncResponse) {
	resp.RequiresReplace = req.StateValue.IsNull() != req.PlanValue.IsNull()
}

// ModifyPlan plans source_zip_hash: the configured value, else the hash of the
// file, and replaces the plugin when it differs from the installed one
func (r *pluginResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() {
		return
	}
	var plan, cfg pluginResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() {
		return
	}
	hash := cfg.SourceZipHash
	switch {
	case plan.SourceZip.IsNull():
		if !cfg.SourceZipHash.IsNull() {
			resp.Diagnostics.AddAttributeError(path.Root("source_zip_hash"), "source_zip_hash without source_zip", "source_zip_hash only applies to a plugin installed from source_zip.")
			return
		}
		hash = types.StringNull()
	case plan.SourceZip.IsUnknown() || !hash.IsNull():
		if hash.IsNull() {
			hash = types.StringUnknown()
		}
	default:
		_, sum, err := readPluginZip(plan.SourceZip.ValueString())
		if err != nil {
			resp.Diagnostics.AddAttributeError(path.Root("source_zip"), "Error reading plugin zip", err.Error()+". Set source_zip_hash to plan without the file.")
			return
		}
		hash = types.StringValue(sum)
	}
	resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("source_zip_hash"), hash)...)
	if req.State.Raw.IsNull() {
		return
	}
	var state pluginResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if !state.SourceZip.IsNull() && !plan.SourceZip.IsNull() && !hash.Equal(state.SourceZipHash) {
		resp.RequiresReplace = append(resp.RequiresReplace, path.Root("source_zip_hash"))
	}
}

// readPluginZip returns the file and its hex SHA-256
func readPluginZip(name string) ([]byte, string, error) {
	data, err := os.ReadFile(name)
	if err != nil {
		return nil, "", err
	}
	sum := sha256.Sum256(data)
	return data, hex.EncodeToString(sum[:]), nil
}

// normalizePluginJSON canonicalizes a JSON document (sorted object keys, no
// insignificant whitespace) so it compares stably against Terraform's
// jsonencode output and the backend's stored form.
func normalizePluginJSON(s string) (string, error) {
	var v any
	if err := json.Unmarshal([]byte(s), &v); err != nil {
		return "", err
	}
	b, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func pluginJSONEqual(a, b string) bool {
	na, ea := normalizePluginJSON(a)
	nb, eb := normalizePluginJSON(b)
	if ea != nil || eb != nil {
		return a == b
	}
	return na == nb
}
