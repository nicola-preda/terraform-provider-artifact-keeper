package provider

import (
	"context"
	"errors"
	"net/http"

	"github.com/hashicorp/terraform-plugin-framework-validators/mapvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/mapplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/nicola-preda/terraform-provider-artifact-keeper/internal/client"
)

var (
	_ resource.Resource                = (*webhookResource)(nil)
	_ resource.ResourceWithConfigure   = (*webhookResource)(nil)
	_ resource.ResourceWithImportState = (*webhookResource)(nil)
	_ resource.ResourceWithModifyPlan  = (*webhookResource)(nil)
)

func NewWebhookResource() resource.Resource { return &webhookResource{} }

type webhookResource struct {
	client *client.Client
}

type webhookResourceModel struct {
	ID                   types.String `tfsdk:"id"`
	Name                 types.String `tfsdk:"name"`
	URL                  types.String `tfsdk:"url"`
	Events               types.List   `tfsdk:"events"`
	Secret               types.String `tfsdk:"secret"`
	SecretWo             types.String `tfsdk:"secret_wo"`
	SecretWoVersion      types.Int64  `tfsdk:"secret_wo_version"`
	SecretRotation       types.Map    `tfsdk:"secret_rotation_trigger"`
	RepositoryID         types.String `tfsdk:"repository_id"`
	Headers              types.Map    `tfsdk:"headers"`
	PayloadTemplate      types.String `tfsdk:"payload_template"`
	EventSchemaVersion   types.String `tfsdk:"event_schema_version"`
	SigningMode          types.String `tfsdk:"signing_mode"`
	IsEnabled            types.Bool   `tfsdk:"is_enabled"`
	SecretDigest         types.String `tfsdk:"secret_digest"`
	SecretRotationActive types.Bool   `tfsdk:"secret_rotation_active"`
	LastTriggeredAt      types.String `tfsdk:"last_triggered_at"`
	CreatedAt            types.String `tfsdk:"created_at"`
}

func (r *webhookResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_webhook"
}

func (r *webhookResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	secretWo, secretWoVersion := writeOnlySecret("secret", true)
	resp.Schema = schema.Schema{
		MarkdownDescription: "An outbound webhook. There's no update for the definition, so changing anything other than `is_enabled` or `secret_rotation_trigger` forces a new webhook. `is_enabled` toggles in place and `secret_rotation_trigger` rotates a server-generated secret in place. Admin-only.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Webhook UUID assigned by Artifact Keeper.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"name": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Webhook name. Changing this forces a new webhook.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"url": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Target URL that receives delivery POSTs. Must not resolve to a private/internal address. Changing this forces a new webhook.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"events": schema.ListAttribute{
				ElementType:         types.StringType,
				Required:            true,
				MarkdownDescription: "Event types that trigger this webhook (e.g. `artifact_uploaded`, `repository_created`, `build_failed`). At least one is required. Changing this forces a new webhook.",
				PlanModifiers:       []planmodifier.List{listplanmodifier.RequiresReplace()},
			},
			"secret": schema.StringAttribute{
				Optional:            true,
				Computed:            true,
				Sensitive:           true,
				MarkdownDescription: "Signing secret used to HMAC delivery bodies. If omitted, the server generates one and it is captured into state here (the API returns it only once, in the raw create response, and never again). Not returned by the API on read; preserved from state. Changing this forces a new webhook, removing it from the configuration keeps the secret in force. Conflicts with `secret_wo`, which keeps a caller-supplied secret out of state.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown(), stringplanmodifier.RequiresReplaceIfConfigured()},
			},
			"secret_wo":         secretWo,
			"secret_wo_version": secretWoVersion,
			"secret_rotation_trigger": schema.MapAttribute{
				ElementType:         types.StringType,
				Optional:            true,
				MarkdownDescription: "Arbitrary values that rotate a server-generated signing secret when they change, like `keepers` on the `random` resources. Artifact Keeper generates the new secret (`POST /webhooks/{id}/rotate-secret`), returns it once and the provider stores it in `secret`. The webhook keeps its id and deliveries, and the previous secret is still accepted for 24 hours so receivers can switch over. A second rotation inside those 24 hours is refused with `409 rotation_already_in_progress`, the apply fails and the next apply after the window retries. Needs `AK_WEBHOOK_SECRET_KEY` on the server. Setting it on create rotates nothing. Conflicts with `secret` and `secret_wo`, a caller-chosen secret cannot be rotated in place.",
				Validators:          []validator.Map{mapvalidator.ConflictsWith(path.MatchRoot("secret"), path.MatchRoot("secret_wo"))},
			},
			"repository_id": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "UUID of the repository this webhook is scoped to. Omit for a global webhook. Changing this forces a new webhook.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"headers": schema.MapAttribute{
				ElementType:         types.StringType,
				Optional:            true,
				Sensitive:           true,
				MarkdownDescription: "Custom HTTP headers to send with each delivery. The API returns header values redacted as `***` (1.10.2), so values are kept from state and only the set of header names is checked for drift; an imported webhook therefore plans a replacement until its headers are configured. Changing this forces a new webhook.",
				PlanModifiers:       []planmodifier.Map{mapplanmodifier.RequiresReplace()},
			},
			"payload_template": schema.StringAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "Payload layout for the target platform. Defaults to `generic`. Changing this forces a new webhook.",
				Validators:          []validator.String{stringvalidator.OneOf("generic", "slack", "microsoft_teams", "discord", "mattermost")},
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown(), stringplanmodifier.RequiresReplace()},
			},
			"event_schema_version": schema.StringAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "Pinned event payload version. Defaults to `2026-04-01`. Changing this forces a new webhook.",
				Validators:          []validator.String{stringvalidator.OneOf("2026-04-01")},
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown(), stringplanmodifier.RequiresReplace()},
			},
			"signing_mode": schema.StringAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "How deliveries are signed (Artifact Keeper 1.11.0): `hmac` (default, with `secret`), `asymmetric` (the instance Ed25519 key, verifiable against `GET /api/v1/webhooks/jwks`), or `both`. The asymmetric modes need `AK_WEBHOOK_SECRET_KEY` on the server. Changing this forces a new webhook.",
				Validators:          []validator.String{stringvalidator.OneOf("hmac", "asymmetric", "both")},
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown(), stringplanmodifier.RequiresReplace()},
			},
			"is_enabled": schema.BoolAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "Whether the webhook is enabled. Defaults to `true`. This is the only attribute that can be changed in place.",
				PlanModifiers:       []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
			},
			"secret_digest": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Short non-reversible identifier for the current signing secret (e.g. `whsec_...abcd`). Null when the webhook is unsigned.",
			},
			"secret_rotation_active": schema.BoolAttribute{
				Computed:            true,
				MarkdownDescription: "True while a previous signing secret is still accepted during a rotation overlap window.",
			},
			"last_triggered_at": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "RFC 3339 timestamp of the last delivery attempt, if any.",
			},
			"created_at": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "RFC 3339 creation timestamp.",
			},
		},
	}
}

func (r *webhookResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = configureClient(req.ProviderData, &resp.Diagnostics)
}

// ModifyPlan plans the secret as unknown when the rotation trigger changes
func (r *webhookResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.State.Raw.IsNull() || req.Plan.Raw.IsNull() {
		return
	}
	var plan, state webhookResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() || !rotationRequested(state.SecretRotation, plan.SecretRotation) {
		return
	}
	resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("secret"), types.StringUnknown())...)
}

func (r *webhookResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan webhookResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	events, d := listToStringSlice(ctx, plan.Events)
	resp.Diagnostics.Append(d...)
	headers, d := mapToStringMap(ctx, plan.Headers)
	resp.Diagnostics.Append(d...)
	if resp.Diagnostics.HasError() {
		return
	}

	createReq := client.CreateWebhookRequest{
		Name:    plan.Name.ValueString(),
		URL:     plan.URL.ValueString(),
		Events:  events,
		Headers: headers,
	}
	if !plan.Secret.IsNull() {
		createReq.Secret = plan.Secret.ValueStringPointer()
	}
	secretWo := secretValue(ctx, req.Config, types.StringNull(), "secret_wo", &resp.Diagnostics)
	if secretWo != nil {
		createReq.Secret = secretWo
	}
	if resp.Diagnostics.HasError() {
		return
	}
	if !plan.RepositoryID.IsNull() {
		createReq.RepositoryID = plan.RepositoryID.ValueStringPointer()
	}
	if !plan.PayloadTemplate.IsNull() && !plan.PayloadTemplate.IsUnknown() {
		createReq.PayloadTemplate = plan.PayloadTemplate.ValueStringPointer()
	}
	if !plan.EventSchemaVersion.IsNull() && !plan.EventSchemaVersion.IsUnknown() {
		createReq.EventSchemaVersion = plan.EventSchemaVersion.ValueStringPointer()
	}
	if !plan.SigningMode.IsNull() && !plan.SigningMode.IsUnknown() {
		createReq.SigningMode = plan.SigningMode.ValueStringPointer()
	}

	wh, generatedSecret, err := r.client.CreateWebhook(ctx, createReq)
	if err != nil {
		resp.Diagnostics.AddError("Error creating webhook", err.Error())
		return
	}

	// Webhooks are created enabled; reconcile if the caller asked otherwise.
	if !plan.IsEnabled.IsNull() && !plan.IsEnabled.IsUnknown() && plan.IsEnabled.ValueBool() != wh.IsEnabled {
		if err := r.client.SetWebhookEnabled(ctx, wh.ID, plan.IsEnabled.ValueBool()); err != nil {
			resp.Diagnostics.AddError("Error setting webhook enabled state", err.Error())
			return
		}
		wh, err = r.client.GetWebhook(ctx, wh.ID)
		if err != nil {
			resp.Diagnostics.AddError("Error reading back created webhook", err.Error())
			return
		}
	}

	d = keepRedactedHeaders(ctx, wh, plan.Headers)
	resp.Diagnostics.Append(d...)
	state, d := webhookToModel(ctx, wh)
	resp.Diagnostics.Append(d...)
	state.keepEmpty(plan)
	state.SecretWoVersion = plan.SecretWoVersion
	state.SecretRotation = plan.SecretRotation
	// The API never returns the secret on read. Preserve the configured secret,
	// or capture the server-generated one (returned only once, on create).
	// The create response echoes a caller-supplied secret too, so keep secret_wo out of state
	switch {
	case !plan.Secret.IsNull() && !plan.Secret.IsUnknown():
		state.Secret = plan.Secret
	case secretWo != nil:
		state.Secret = types.StringNull()
	case generatedSecret != nil:
		state.Secret = types.StringValue(*generatedSecret)
	default:
		state.Secret = types.StringNull()
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}

func (r *webhookResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state webhookResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	wh, err := r.client.GetWebhook(ctx, state.ID.ValueString())
	if err != nil {
		if client.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Error reading webhook", err.Error())
		return
	}

	d := keepRedactedHeaders(ctx, wh, state.Headers)
	resp.Diagnostics.Append(d...)
	refreshed, d := webhookToModel(ctx, wh)
	resp.Diagnostics.Append(d...)
	refreshed.keepEmpty(state)
	refreshed.Secret = state.Secret // not returned by the API; preserved from config
	refreshed.SecretWoVersion = state.SecretWoVersion
	refreshed.SecretRotation = state.SecretRotation
	resp.Diagnostics.Append(resp.State.Set(ctx, refreshed)...)
}

// Update reconciles is_enabled and rotates the secret, every other attribute
// forces replacement
func (r *webhookResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, prior webhookResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &prior)...)
	if resp.Diagnostics.HasError() {
		return
	}

	secret := plan.Secret
	if secret.IsUnknown() {
		secret = prior.Secret
	}
	if rotationRequested(prior.SecretRotation, plan.SecretRotation) {
		rotated, err := r.client.RotateWebhookSecret(ctx, plan.ID.ValueString())
		if err != nil {
			detail := err.Error()
			var ae *client.APIError
			if errors.As(err, &ae) && ae.StatusCode == http.StatusConflict {
				detail = "Artifact Keeper accepts one rotation per 24 hours, the previous secret's overlap window is still open. Apply again once it has passed.\n\n" + detail
			}
			resp.Diagnostics.AddError("Error rotating webhook secret", detail)
			// Keep the prior trigger and secret, so the next apply retries
			resp.Diagnostics.Append(resp.State.Set(ctx, prior)...)
			return
		}
		secret = types.StringValue(rotated.Secret)
	}

	if !plan.IsEnabled.IsNull() && !plan.IsEnabled.IsUnknown() {
		if err := r.client.SetWebhookEnabled(ctx, plan.ID.ValueString(), plan.IsEnabled.ValueBool()); err != nil {
			resp.Diagnostics.AddError("Error setting webhook enabled state", err.Error())
			return
		}
	}

	wh, err := r.client.GetWebhook(ctx, plan.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Error reading webhook", err.Error())
		return
	}

	d := keepRedactedHeaders(ctx, wh, plan.Headers)
	resp.Diagnostics.Append(d...)
	state, d := webhookToModel(ctx, wh)
	resp.Diagnostics.Append(d...)
	state.keepEmpty(plan)
	state.Secret = secret
	state.SecretWoVersion = plan.SecretWoVersion
	state.SecretRotation = plan.SecretRotation
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}

func (r *webhookResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state webhookResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.DeleteWebhook(ctx, state.ID.ValueString()); err != nil && !client.IsNotFound(err) {
		resp.Diagnostics.AddError("Error deleting webhook", err.Error())
	}
}

func (r *webhookResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

// redactedHeaderValue is what the API returns in place of every header value (1.10.2, #3901).
const redactedHeaderValue = "***"

// keepRedactedHeaders puts the known value back for each header the API redacted.
func keepRedactedHeaders(ctx context.Context, wh *client.Webhook, known types.Map) diag.Diagnostics {
	prior, d := mapToStringMap(ctx, known)
	for k, v := range wh.Headers {
		if p, ok := prior[k]; ok && v == redactedHeaderValue {
			wh.Headers[k] = p
		}
	}
	return d
}

func webhookToModel(ctx context.Context, wh *client.Webhook) (webhookResourceModel, diag.Diagnostics) {
	var diags diag.Diagnostics
	events, d := stringListValue(ctx, wh.Events)
	diags.Append(d...)
	headers, d := stringMapValue(ctx, wh.Headers)
	diags.Append(d...)
	return webhookResourceModel{
		ID:                   types.StringValue(wh.ID),
		Name:                 types.StringValue(wh.Name),
		URL:                  types.StringValue(wh.URL),
		Events:               events,
		RepositoryID:         stringPointerValue(wh.RepositoryID),
		Headers:              headers,
		PayloadTemplate:      types.StringValue(wh.PayloadTemplate),
		EventSchemaVersion:   types.StringValue(wh.EventSchemaVersion),
		SigningMode:          types.StringValue(wh.SigningMode),
		IsEnabled:            types.BoolValue(wh.IsEnabled),
		SecretDigest:         stringPointerValue(wh.SecretDigest),
		SecretRotationActive: types.BoolValue(wh.SecretRotationActive),
		LastTriggeredAt:      stringPointerValue(wh.LastTriggeredAt),
		CreatedAt:            types.StringValue(wh.CreatedAt),
		SecretRotation:       types.MapNull(types.StringType),
	}, diags
}

func (m *webhookResourceModel) keepEmpty(prior webhookResourceModel) {
	m.Headers = keepEmptyMap(prior.Headers, m.Headers)
}
