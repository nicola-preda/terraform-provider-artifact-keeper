package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/nicola-preda/terraform-provider-artifact-keeper/internal/client"
)

// systemSettingsID is the fixed id for the settings singleton (no per-object id
// server-side), keeping plans and imports stable.
const systemSettingsID = "system"

var (
	_ resource.Resource                = (*systemSettingsResource)(nil)
	_ resource.ResourceWithConfigure   = (*systemSettingsResource)(nil)
	_ resource.ResourceWithImportState = (*systemSettingsResource)(nil)
)

func NewSystemSettingsResource() resource.Resource { return &systemSettingsResource{} }

type systemSettingsResource struct {
	client *client.Client
}

type systemSettingsResourceModel struct {
	ID                        types.String `tfsdk:"id"`
	StorageBackend            types.String `tfsdk:"storage_backend"`
	StoragePath               types.String `tfsdk:"storage_path"`
	Environment               types.String `tfsdk:"environment"`
	AllowAnonymousDownload    types.Bool   `tfsdk:"allow_anonymous_download"`
	MaxUploadSizeBytes        types.Int64  `tfsdk:"max_upload_size_bytes"`
	RetentionDays             types.Int64  `tfsdk:"retention_days"`
	AuditRetentionDays        types.Int64  `tfsdk:"audit_retention_days"`
	BackupRetentionCount      types.Int64  `tfsdk:"backup_retention_count"`
	EdgeStaleThresholdMinutes types.Int64  `tfsdk:"edge_stale_threshold_minutes"`
	BuildRetentionDays        types.Int64  `tfsdk:"build_retention_days"`
	BuildRetentionKeepLast    types.Int64  `tfsdk:"build_retention_keep_last"`
}

func (r *systemSettingsResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_system_settings"
}

func (r *systemSettingsResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Instance-wide Artifact Keeper settings, a singleton (one record always exists; no create/delete). Applying writes the tunable values; destroying only stops Terraform managing them (they persist server-side). Import with any id.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Constant `system`. The settings are a singleton with no server-assigned id.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"storage_backend": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Read-only storage backend name, derived from the server's deployment config.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"storage_path": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Read-only storage path, derived from the server's deployment config.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"environment": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Read-only deployment environment name, sourced from the server's `ENVIRONMENT` config value.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"allow_anonymous_download": schema.BoolAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "Whether unauthenticated clients may download artifacts. Never enforced by the backend and removed in Artifact Keeper 1.12, which refuses it with `400`: anonymous access is `guest_access_enabled` on `artifactkeeper_runtime_settings`. Null when the backend no longer reports it.",
				DeprecationMessage:  "Removed in Artifact Keeper 1.12, which refuses it with 400. Use guest_access_enabled on artifactkeeper_runtime_settings.",
				PlanModifiers:       []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
			},
			"max_upload_size_bytes": schema.Int64Attribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "Maximum artifact upload size, in bytes: the server's `MAX_UPLOAD_SIZE`, read-only since Artifact Keeper 1.12. A configured value is ignored and never sent, it stays in state as written. Left unset, the server's value is read back.",
				DeprecationMessage:  "Artifact Keeper 1.12 and later no longer accept max_upload_size_bytes, the limit comes from MAX_UPLOAD_SIZE on the server. The configured value is ignored, remove it from the configuration.",
				PlanModifiers:       []planmodifier.Int64{int64planmodifier.UseStateForUnknown(), uploadSizeUnset{}},
			},
			"retention_days": schema.Int64Attribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "Number of days artifacts are retained.",
				PlanModifiers:       []planmodifier.Int64{int64planmodifier.UseStateForUnknown()},
			},
			"audit_retention_days": schema.Int64Attribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "Number of days audit-log entries are retained.",
				PlanModifiers:       []planmodifier.Int64{int64planmodifier.UseStateForUnknown()},
			},
			"backup_retention_count": schema.Int64Attribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "Number of backups to keep before pruning the oldest.",
				PlanModifiers:       []planmodifier.Int64{int64planmodifier.UseStateForUnknown()},
			},
			"edge_stale_threshold_minutes": schema.Int64Attribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "Minutes after which an edge node is considered stale.",
				PlanModifiers:       []planmodifier.Int64{int64planmodifier.UseStateForUnknown()},
			},
			"build_retention_days": schema.Int64Attribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "Build records finished more than this many days ago are deleted hourly, `0` (the default) turns it off, up to `36500` (Artifact Keeper 1.13). Null on older backends.",
				PlanModifiers:       []planmodifier.Int64{int64planmodifier.UseStateForUnknown()},
			},
			"build_retention_keep_last": schema.Int64Attribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "Only the newest this many finished builds per build name and owner are kept, applied hourly, `0` (the default) turns it off, up to `100000` (Artifact Keeper 1.13). Null on older backends.",
				PlanModifiers:       []planmodifier.Int64{int64planmodifier.UseStateForUnknown()},
			},
		},
	}
}

func (r *systemSettingsResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = configureClient(req.ProviderData, &resp.Diagnostics)
}

func (r *systemSettingsResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan systemSettingsResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	out, err := r.writeSettings(ctx, plan)
	if err != nil {
		resp.Diagnostics.AddError("Error configuring system settings", err.Error())
		return
	}

	resp.Diagnostics.Append(keepConfiguredUploadSize(ctx, req.Config, resp.Private)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, systemSettingsAfterWrite(plan, out))...)
}

func (r *systemSettingsResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state systemSettingsResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Singleton always exists: never RemoveResource, any error is a real failure.
	out, err := r.client.GetSystemSettings(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Error reading system settings", err.Error())
		return
	}

	refreshed := systemSettingsToModel(out)
	configured, d := req.Private.GetKey(ctx, uploadSizeConfiguredKey)
	resp.Diagnostics.Append(d...)
	if string(configured) == "true" && !state.MaxUploadSizeBytes.IsNull() {
		refreshed.MaxUploadSizeBytes = state.MaxUploadSizeBytes
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, refreshed)...)
}

func (r *systemSettingsResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan systemSettingsResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	out, err := r.writeSettings(ctx, plan)
	if err != nil {
		resp.Diagnostics.AddError("Error updating system settings", err.Error())
		return
	}

	resp.Diagnostics.Append(keepConfiguredUploadSize(ctx, req.Config, resp.Private)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, systemSettingsAfterWrite(plan, out))...)
}

func (r *systemSettingsResource) Delete(_ context.Context, _ resource.DeleteRequest, _ *resource.DeleteResponse) {
	// No-op: DB-backed singleton, no delete endpoint. Destroy just drops it from
	// state; settings persist server-side.
}

func (r *systemSettingsResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	// Any import id accepted; normalized to the constant id by the next Read.
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

// writeSettings POSTs the plan's tunable values then GETs them back. GETs
// current settings first for the read-only fields (required in the body) and to
// fill any tunable the config leaves unset.
func (r *systemSettingsResource) writeSettings(ctx context.Context, plan systemSettingsResourceModel) (*client.SystemSettings, error) {
	cur, err := r.client.GetSystemSettings(ctx)
	if err != nil {
		return nil, err
	}

	if _, err := r.client.UpdateSystemSettings(ctx, systemSettingsRequestFromModel(plan, cur)); err != nil {
		return nil, err
	}

	return r.client.GetSystemSettings(ctx)
}

// systemSettingsRequestFromModel builds the POST body from the plan, using
// current server values (cur) for read-only fields and unset tunables. A
// configured max_upload_size_bytes is never sent: the body carries the server's
// own value, which 1.12+ accepts as unchanged and older servers require.
func systemSettingsRequestFromModel(m systemSettingsResourceModel, cur *client.SystemSettings) client.SystemSettings {
	req := *cur // start from current server state (incl. read-only fields)

	if !m.AllowAnonymousDownload.IsNull() && !m.AllowAnonymousDownload.IsUnknown() {
		req.AllowAnonymousDownload = m.AllowAnonymousDownload.ValueBoolPointer()
	}
	if !m.RetentionDays.IsNull() && !m.RetentionDays.IsUnknown() {
		req.RetentionDays = m.RetentionDays.ValueInt64()
	}
	if !m.AuditRetentionDays.IsNull() && !m.AuditRetentionDays.IsUnknown() {
		req.AuditRetentionDays = m.AuditRetentionDays.ValueInt64()
	}
	if !m.BackupRetentionCount.IsNull() && !m.BackupRetentionCount.IsUnknown() {
		req.BackupRetentionCount = m.BackupRetentionCount.ValueInt64()
	}
	if !m.EdgeStaleThresholdMinutes.IsNull() && !m.EdgeStaleThresholdMinutes.IsUnknown() {
		req.EdgeStaleThresholdMinutes = m.EdgeStaleThresholdMinutes.ValueInt64()
	}
	if !m.BuildRetentionDays.IsNull() && !m.BuildRetentionDays.IsUnknown() {
		req.BuildRetentionDays = m.BuildRetentionDays.ValueInt64Pointer()
	}
	if !m.BuildRetentionKeepLast.IsNull() && !m.BuildRetentionKeepLast.IsUnknown() {
		req.BuildRetentionKeepLast = m.BuildRetentionKeepLast.ValueInt64Pointer()
	}
	return req
}

// uploadSizeConfiguredKey marks in private state that the configuration sets
// the deprecated max_upload_size_bytes, so Read keeps that value instead of the
// server's and the plan stays empty
const uploadSizeConfiguredKey = "max_upload_size_bytes_configured"

type privateState interface {
	SetKey(ctx context.Context, key string, value []byte) diag.Diagnostics
}

func keepConfiguredUploadSize(ctx context.Context, config tfsdk.Config, private privateState) diag.Diagnostics {
	var v types.Int64
	diags := config.GetAttribute(ctx, path.Root("max_upload_size_bytes"), &v)
	flag := "false"
	if !v.IsNull() {
		flag = "true"
	}
	return append(diags, private.SetKey(ctx, uploadSizeConfiguredKey, []byte(flag))...)
}

// uploadSizeUnset plans the server's value again once a configuration stops
// setting max_upload_size_bytes, which Read alone would keep
type uploadSizeUnset struct{}

func (uploadSizeUnset) Description(context.Context) string {
	return "Reads the server's value again once the configuration stops setting it."
}

func (m uploadSizeUnset) MarkdownDescription(ctx context.Context) string { return m.Description(ctx) }

func (uploadSizeUnset) PlanModifyInt64(ctx context.Context, req planmodifier.Int64Request, resp *planmodifier.Int64Response) {
	if !req.ConfigValue.IsNull() || req.State.Raw.IsNull() {
		return
	}
	configured, diags := req.Private.GetKey(ctx, uploadSizeConfiguredKey)
	resp.Diagnostics.Append(diags...)
	if string(configured) == "true" {
		resp.PlanValue = types.Int64Unknown()
	}
}

// systemSettingsAfterWrite is the state after a write: the server's values,
// except a planned max_upload_size_bytes, which Terraform requires back as is
func systemSettingsAfterWrite(plan systemSettingsResourceModel, out *client.SystemSettings) systemSettingsResourceModel {
	m := systemSettingsToModel(out)
	if !plan.MaxUploadSizeBytes.IsNull() && !plan.MaxUploadSizeBytes.IsUnknown() {
		m.MaxUploadSizeBytes = plan.MaxUploadSizeBytes
	}
	return m
}

func systemSettingsToModel(s *client.SystemSettings) systemSettingsResourceModel {
	return systemSettingsResourceModel{
		ID:                        types.StringValue(systemSettingsID),
		StorageBackend:            types.StringValue(s.StorageBackend),
		StoragePath:               types.StringValue(s.StoragePath),
		Environment:               types.StringValue(s.Environment),
		AllowAnonymousDownload:    types.BoolPointerValue(s.AllowAnonymousDownload),
		MaxUploadSizeBytes:        types.Int64Value(s.MaxUploadSizeBytes),
		RetentionDays:             types.Int64Value(s.RetentionDays),
		AuditRetentionDays:        types.Int64Value(s.AuditRetentionDays),
		BackupRetentionCount:      types.Int64Value(s.BackupRetentionCount),
		EdgeStaleThresholdMinutes: types.Int64Value(s.EdgeStaleThresholdMinutes),
		BuildRetentionDays:        types.Int64PointerValue(s.BuildRetentionDays),
		BuildRetentionKeepLast:    types.Int64PointerValue(s.BuildRetentionKeepLast),
	}
}
