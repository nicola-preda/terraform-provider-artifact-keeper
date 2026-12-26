package provider

import (
	"context"
	"encoding/json"

	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/setplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/nicola-preda/terraform-provider-artifact-keeper/internal/client"
)

// tokenScopes is the canonical API token scope vocabulary the backend accepts
// (token_service.rs ALLOWED_SCOPES). The mint endpoints reject anything else
// with a 400, so the token resources validate against it at plan time.
var tokenScopes = []string{
	"read:artifacts", "write:artifacts", "delete:artifacts", "promote:artifacts",
	"read:repositories", "write:repositories", "delete:repositories",
	"read:users", "write:users", "trigger:sync", "write:findings", "admin", "*",
}

var (
	_ resource.Resource                = (*apiTokenResource)(nil)
	_ resource.ResourceWithConfigure   = (*apiTokenResource)(nil)
	_ resource.ResourceWithImportState = (*apiTokenResource)(nil)
)

func NewApiTokenResource() resource.Resource { return &apiTokenResource{} }

type apiTokenResource struct {
	client *client.Client
}

type apiTokenResourceModel struct {
	ID            types.String `tfsdk:"id"`
	Name          types.String `tfsdk:"name"`
	Scopes        types.List   `tfsdk:"scopes"`
	ExpiresInDays types.Int64  `tfsdk:"expires_in_days"`
	RepoSelector  types.String `tfsdk:"repo_selector"`
	RepositoryIDs types.Set    `tfsdk:"repository_ids"`
	Token         types.String `tfsdk:"token"`
	TokenPrefix   types.String `tfsdk:"token_prefix"`
	ExpiresAt     types.String `tfsdk:"expires_at"`
	LastUsedAt    types.String `tfsdk:"last_used_at"`
	CreatedAt     types.String `tfsdk:"created_at"`
}

func (r *apiTokenResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_api_token"
}

func (r *apiTokenResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Creates an API token for the authenticated user (e.g. for peer-to-peer replication credentials). Tokens are immutable; any change forces a new token. The secret is returned only on creation. From Artifact Keeper 1.13.4 a token minted through an API token expires no later than that token and is revoked with it, so when the provider authenticates with an API token, revoking or replacing that token revokes this one and the next plan recreates it. A provider that signs in with `username` and `password` mints unbound tokens.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"name": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Display name for the token.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"scopes": schema.ListAttribute{
				ElementType:         types.StringType,
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "Token scopes (e.g. `[\"admin\"]` for peering, or `read:artifacts`/`write:artifacts`). Defaults to `[\"read:artifacts\"]`, an empty list is refused because the backend stores the default for it.",
				Validators:          []validator.List{listvalidator.SizeAtLeast(1), listvalidator.ValueStringsAre(stringvalidator.OneOf(tokenScopes...))},
				PlanModifiers:       []planmodifier.List{listplanmodifier.UseStateForUnknown(), listplanmodifier.RequiresReplace()},
			},
			"expires_in_days": schema.Int64Attribute{
				Optional:            true,
				MarkdownDescription: "Days until expiry (1-365). Omit for a non-expiring token.",
				PlanModifiers:       []planmodifier.Int64{int64planmodifier.RequiresReplace()},
			},
			"repo_selector": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "Restrict the token to the repositories this selector matches, as a JSON object, e.g. `jsonencode({ match_formats = [\"docker\"] })`. Keys are `match_formats`, `match_labels`, `match_pattern` and `match_repos`; the server refuses an empty or unknown-key selector. Resolved at auth time, so new matching repos are picked up. Requires Artifact Keeper 1.10.2 or later. Read back from Artifact Keeper 1.13.3 on, so an imported token shows its selector, older servers keep the configured value. Changing this forces a new token.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"repository_ids": schema.SetAttribute{
				ElementType:         types.StringType,
				Computed:            true,
				MarkdownDescription: "Explicit repository ids the token is restricted to, empty when it has none (Artifact Keeper 1.13.3, null before).",
				PlanModifiers:       []planmodifier.Set{setplanmodifier.UseStateForUnknown()},
			},
			"token": schema.StringAttribute{
				Computed:            true,
				Sensitive:           true,
				MarkdownDescription: "The plaintext token. Only known at creation; not recoverable later (and not populated on import).",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"token_prefix": schema.StringAttribute{
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"expires_at":   schema.StringAttribute{Computed: true},
			"last_used_at": schema.StringAttribute{Computed: true},
			"created_at": schema.StringAttribute{
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
		},
	}
}

func (r *apiTokenResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = configureClient(req.ProviderData, &resp.Diagnostics)
}

func (r *apiTokenResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan apiTokenResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	scopes, d := listToStringSlice(ctx, plan.Scopes)
	resp.Diagnostics.Append(d...)
	if resp.Diagnostics.HasError() {
		return
	}

	createReq := client.CreateApiTokenRequest{Name: plan.Name.ValueString(), Scopes: scopes}
	if !plan.ExpiresInDays.IsNull() {
		createReq.ExpiresInDays = plan.ExpiresInDays.ValueInt64Pointer()
	}
	if !plan.RepoSelector.IsNull() {
		createReq.RepoSelector = json.RawMessage(plan.RepoSelector.ValueString())
	}

	created, err := r.client.CreateApiToken(ctx, createReq)
	if err != nil {
		resp.Diagnostics.AddError("Error creating API token", err.Error())
		return
	}

	// The create response omits scopes/prefix/expiry, so read the metadata back.
	meta, err := r.client.GetApiToken(ctx, created.ID)
	if err != nil {
		resp.Diagnostics.AddError("Error reading back created API token", err.Error())
		return
	}

	state, d := apiTokenToModel(ctx, meta)
	resp.Diagnostics.Append(d...)
	state.Token = types.StringValue(created.Token)
	state.RepoSelector = plan.RepoSelector
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}

func (r *apiTokenResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state apiTokenResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	meta, err := r.client.GetApiToken(ctx, state.ID.ValueString())
	if err != nil {
		if client.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Error reading API token", err.Error())
		return
	}

	refreshed, d := apiTokenToModel(ctx, meta)
	resp.Diagnostics.Append(d...)
	refreshed.Token = state.Token // secret preserved; never returned by the API
	refreshed.RepoSelector = tokenRepoSelector(state.RepoSelector, meta.RepoSelector)
	resp.Diagnostics.Append(resp.State.Set(ctx, refreshed)...)
}

// Update never runs: every field forces replacement. Here to satisfy the interface.
func (r *apiTokenResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan apiTokenResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
}

func (r *apiTokenResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state apiTokenResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.DeleteApiToken(ctx, state.ID.ValueString()); err != nil && !client.IsNotFound(err) {
		resp.Diagnostics.AddError("Error deleting API token", err.Error())
	}
}

func (r *apiTokenResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func apiTokenToModel(ctx context.Context, t *client.ApiToken) (apiTokenResourceModel, diag.Diagnostics) {
	scopes, d := stringListValue(ctx, t.Scopes)
	repoIDs := types.SetNull(types.StringType)
	if t.RepositoryIDs != nil {
		var d2 diag.Diagnostics
		repoIDs, d2 = types.SetValueFrom(ctx, types.StringType, *t.RepositoryIDs)
		d.Append(d2...)
	}
	return apiTokenResourceModel{
		ID:            types.StringValue(t.ID),
		Name:          types.StringValue(t.Name),
		Scopes:        scopes,
		TokenPrefix:   types.StringValue(t.TokenPrefix),
		ExpiresAt:     stringPointerValue(t.ExpiresAt),
		LastUsedAt:    stringPointerValue(t.LastUsedAt),
		CreatedAt:     types.StringValue(t.CreatedAt),
		RepositoryIDs: repoIDs,
	}, d
}

// tokenRepoSelector reads a token's repo_selector back, keeping the prior value
// when it says the same thing or when the server does not report it (before 1.13.3)
func tokenRepoSelector(prior types.String, got json.RawMessage) types.String {
	if got == nil {
		return prior
	}
	return jsonKeepPrior(prior, got)
}
