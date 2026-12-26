package provider

import (
	"context"
	"regexp"
	"slices"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/nicola-preda/terraform-provider-artifact-keeper/internal/client"
)

var (
	_ resource.Resource                = (*signingKeyResource)(nil)
	_ resource.ResourceWithConfigure   = (*signingKeyResource)(nil)
	_ resource.ResourceWithImportState = (*signingKeyResource)(nil)
	_ resource.ResourceWithModifyPlan  = (*signingKeyResource)(nil)
)

// NewSigningKeyResource is the factory registered with the provider.
func NewSigningKeyResource() resource.Resource { return &signingKeyResource{} }

type signingKeyResource struct {
	client *client.Client
}

// signingKeyResourceModel maps the resource schema. Attribute names mirror the
// Artifact Keeper API fields exactly.
type signingKeyResourceModel struct {
	ID           types.String `tfsdk:"id"`
	RepositoryID types.String `tfsdk:"repository_id"`
	Name         types.String `tfsdk:"name"`
	KeyType      types.String `tfsdk:"key_type"`
	Fingerprint  types.String `tfsdk:"fingerprint"`
	KeyID        types.String `tfsdk:"key_id"`
	PublicKeyPEM types.String `tfsdk:"public_key_pem"`
	Algorithm    types.String `tfsdk:"algorithm"`
	UIDName      types.String `tfsdk:"uid_name"`
	UIDEmail     types.String `tfsdk:"uid_email"`
	ExpiresAt    types.String `tfsdk:"expires_at"`
	IsActive     types.Bool   `tfsdk:"is_active"`
	CreatedAt    types.String `tfsdk:"created_at"`
	LastUsedAt   types.String `tfsdk:"last_used_at"`

	RotationTrigger types.Map  `tfsdk:"rotation_trigger"`
	Revoked         types.Bool `tfsdk:"revoked"`
	PreviousKeyIDs  types.List `tfsdk:"previous_key_ids"`
}

func (r *signingKeyResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_signing_key"
}

func (r *signingKeyResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages a signing key used to sign repository metadata/packages in Artifact Keeper. The key's own fields are immutable, a change forces a new key. `rotation_trigger` rotates it in place and `revoked` revokes it. Only the public key material is exposed, the private key is never returned. Artifact Keeper cannot unbind a key from a repository's signing config, so a key in use deletes only once its repository is gone, or once the config points at another key: use `create_before_destroy` when replacing one. A repository delete finishes in a background job, so a key bound to it can fail to delete in the same run, the next apply deletes it.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Signing key UUID assigned by Artifact Keeper.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"repository_id": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "UUID of the repository this key belongs to. Omit for a global (instance-wide) key. Changing this forces a new key.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"name": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Display name for the signing key. Changing this forces a new key. A rotated successor carries the server's ` (rotated)` suffix, state keeps the configured name.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"key_type": schema.StringAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "Key family: `rsa` (default) or `gpg`. Debian/RPM repositories sign metadata with OpenPGP and require `gpg`. Set the RSA key size via `algorithm`, not here, an RSA size variant passed as `key_type` is normalized to `rsa` by the server and causes a plan inconsistency. Changing this forces a new key.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown(), stringplanmodifier.RequiresReplace()},
			},
			"algorithm": schema.StringAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "Key algorithm: `rsa4096` (default), `rsa2048`, or `ed25519` (with `key_type = \"gpg\"` only, Artifact Keeper 1.11.0). Changing this forces a new key.",
				Validators:          []validator.String{stringvalidator.OneOf("rsa2048", "rsa4096", "ed25519")},
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown(), stringplanmodifier.RequiresReplace()},
			},
			"uid_name": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "OpenPGP user-ID name embedded in a `gpg` key. Changing this forces a new key.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"uid_email": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "OpenPGP user-ID email embedded in a `gpg` key. Changing this forces a new key.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"fingerprint": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Key fingerprint, if applicable.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"key_id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "OpenPGP key ID, if applicable.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"public_key_pem": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "The public key in PEM format, for client import. Not secret.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"expires_at": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "RFC 3339 expiry timestamp, if the key expires.",
			},
			"is_active": schema.BoolAttribute{
				Computed:            true,
				MarkdownDescription: "Whether the key is currently active (revoking or rotating the key out-of-band clears this).",
			},
			"created_at": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "RFC 3339 creation timestamp.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"last_used_at": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "RFC 3339 timestamp of the key's last use, if ever used.",
			},
			"rotation_trigger": schema.MapAttribute{
				ElementType:         types.StringType,
				Optional:            true,
				MarkdownDescription: "Arbitrary values that rotate the key when they change, like `keepers` on the `random` resources. Rotating generates a successor with the same type and algorithm, deactivates this key and moves the repository's signing config to the successor, so `id`, `fingerprint`, `key_id` and `public_key_pem` change. A `gpg` predecessor keeps co-signing Debian and RPM metadata for the server's overlap window (`SIGNING_KEY_ROTATION_OVERLAP_SECS`, 14 days by default). Setting it on create rotates nothing.",
			},
			"revoked": schema.BoolAttribute{
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(false),
				MarkdownDescription: "Revoke the key: it stops signing at once and a rotation predecessor stops co-signing. Revoking cannot be undone, setting it back to `false` forces a new key. A revoked key cannot be rotated. Defaults to `false`.",
				PlanModifiers:       []planmodifier.Bool{boolplanmodifier.RequiresReplaceIf(unrevokeRequiresReplace, "Revoking cannot be undone, a new key replaces this one.", "Revoking cannot be undone, a new key replaces this one.")},
			},
			"previous_key_ids": schema.ListAttribute{
				ElementType:         types.StringType,
				Computed:            true,
				MarkdownDescription: "UUIDs of the keys this one was rotated from, oldest first. They stay in Artifact Keeper for the overlap window and are deleted with the resource.",
				PlanModifiers:       []planmodifier.List{listplanmodifier.UseStateForUnknown()},
			},
		},
	}
}

func (r *signingKeyResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = configureClient(req.ProviderData, &resp.Diagnostics)
}

// unrevokeRequiresReplace replaces a revoked key whose config no longer asks for it
func unrevokeRequiresReplace(_ context.Context, req planmodifier.BoolRequest, resp *boolplanmodifier.RequiresReplaceIfFuncResponse) {
	resp.RequiresReplace = req.StateValue.ValueBool() && !req.PlanValue.IsUnknown() && !req.PlanValue.ValueBool()
}

// ModifyPlan marks what a rotation changes as unknown, those attributes keep
// their state value on every other update
func (r *signingKeyResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.State.Raw.IsNull() || req.Plan.Raw.IsNull() {
		return
	}
	var plan, state signingKeyResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() || !rotationRequested(state.RotationTrigger, plan.RotationTrigger) {
		return
	}
	if state.Revoked.ValueBool() && plan.Revoked.ValueBool() {
		resp.Diagnostics.AddAttributeError(path.Root("rotation_trigger"), "Revoked signing key cannot be rotated", "Artifact Keeper only rotates an active key. Set `revoked = false` to replace the key with a new one instead.")
		return
	}
	for _, a := range []string{"id", "fingerprint", "key_id", "public_key_pem", "created_at"} {
		resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root(a), types.StringUnknown())...)
	}
	resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("previous_key_ids"), types.ListUnknown(types.StringType))...)
}

// rotationRequested reports a changed trigger. Adding a trigger to a key that
// had none rotates too, removing it does not
func rotationRequested(prior, planned types.Map) bool {
	if planned.IsNull() || planned.IsUnknown() {
		return false
	}
	return !planned.Equal(prior)
}

func (r *signingKeyResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan signingKeyResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	createReq := client.CreateSigningKeyRequest{Name: plan.Name.ValueString()}
	if !plan.RepositoryID.IsNull() {
		createReq.RepositoryID = plan.RepositoryID.ValueStringPointer()
	}
	if !plan.KeyType.IsNull() && !plan.KeyType.IsUnknown() {
		createReq.KeyType = plan.KeyType.ValueStringPointer()
	}
	if !plan.Algorithm.IsNull() && !plan.Algorithm.IsUnknown() {
		createReq.Algorithm = plan.Algorithm.ValueStringPointer()
	}
	if !plan.UIDName.IsNull() {
		createReq.UIDName = plan.UIDName.ValueStringPointer()
	}
	if !plan.UIDEmail.IsNull() {
		createReq.UIDEmail = plan.UIDEmail.ValueStringPointer()
	}

	key, err := r.client.CreateSigningKey(ctx, createReq)
	if err != nil {
		resp.Diagnostics.AddError("Error creating signing key", err.Error())
		return
	}
	if plan.Revoked.ValueBool() {
		if err := r.client.RevokeSigningKey(ctx, key.ID); err != nil {
			resp.Diagnostics.AddError("Error revoking signing key", err.Error())
		}
		if key, err = r.client.GetSigningKey(ctx, key.ID); err != nil {
			resp.Diagnostics.AddError("Error reading signing key", err.Error())
			return
		}
	}

	m := signingKeyToModel(key, plan.Name)
	m.RotationTrigger = plan.RotationTrigger
	m.Revoked = plan.Revoked
	m.PreviousKeyIDs = types.ListValueMust(types.StringType, nil)
	resp.Diagnostics.Append(resp.State.Set(ctx, m)...)
}

func (r *signingKeyResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state signingKeyResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	key, err := r.client.GetSigningKey(ctx, state.ID.ValueString())
	if err != nil {
		if client.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Error reading signing key", err.Error())
		return
	}

	m := signingKeyToModel(key, state.Name)
	m.RotationTrigger = state.RotationTrigger
	m.Revoked = state.Revoked
	if m.Revoked.IsNull() {
		m.Revoked = types.BoolValue(!key.IsActive)
	}
	m.PreviousKeyIDs = state.PreviousKeyIDs
	if m.PreviousKeyIDs.IsNull() {
		m.PreviousKeyIDs = types.ListValueMust(types.StringType, nil)
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, m)...)
}

// Update rotates and revokes, every other change forces a new key
func (r *signingKeyResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state signingKeyResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id := state.ID.ValueString()
	var previous []string
	resp.Diagnostics.Append(state.PreviousKeyIDs.ElementsAs(ctx, &previous, false)...)
	if resp.Diagnostics.HasError() {
		return
	}
	revoked := state.Revoked.ValueBool()

	if rotationRequested(state.RotationTrigger, plan.RotationTrigger) {
		next, err := r.client.RotateSigningKey(ctx, id)
		if err != nil {
			resp.Diagnostics.AddError("Error rotating signing key", err.Error())
			resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
			return
		}
		previous = append(previous, id)
		id = next.ID
		revoked = false
	}
	if plan.Revoked.ValueBool() && !revoked {
		if err := r.client.RevokeSigningKey(ctx, id); err != nil {
			resp.Diagnostics.AddError("Error revoking signing key", err.Error())
			return
		}
	}

	key, err := r.client.GetSigningKey(ctx, id)
	if err != nil {
		resp.Diagnostics.AddError("Error reading signing key", err.Error())
		return
	}
	m := signingKeyToModel(key, plan.Name)
	m.RotationTrigger = plan.RotationTrigger
	m.Revoked = plan.Revoked
	prev, diags := types.ListValueFrom(ctx, types.StringType, previous)
	resp.Diagnostics.Append(diags...)
	m.PreviousKeyIDs = prev
	resp.Diagnostics.Append(resp.State.Set(ctx, m)...)
}

// Delete removes the key, then its predecessors newest first, each successor
// references the key it was rotated from
func (r *signingKeyResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state signingKeyResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var previous []string
	resp.Diagnostics.Append(state.PreviousKeyIDs.ElementsAs(ctx, &previous, false)...)
	slices.Reverse(previous)
	for _, id := range append([]string{state.ID.ValueString()}, previous...) {
		if err := r.client.DeleteSigningKey(ctx, id); err != nil && !client.IsNotFound(err) {
			resp.Diagnostics.AddError("Error deleting signing key", err.Error())
			return
		}
	}
}

func (r *signingKeyResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

var rotatedKeyName = regexp.MustCompile(`^(.*) \(rotated(?: \d+)?\)$`)

// signingKeyName keeps the configured name when the server reports it with
// the suffix a rotation appends
func signingKeyName(prior types.String, server string) types.String {
	if !prior.IsNull() && !prior.IsUnknown() {
		if server == prior.ValueString() {
			return prior
		}
		if m := rotatedKeyName.FindStringSubmatch(server); m != nil && m[1] == prior.ValueString() {
			return prior
		}
	}
	return types.StringValue(server)
}

func signingKeyToModel(k *client.SigningKey, priorName types.String) signingKeyResourceModel {
	return signingKeyResourceModel{
		ID:              types.StringValue(k.ID),
		RepositoryID:    stringPointerValue(k.RepositoryID),
		Name:            signingKeyName(priorName, k.Name),
		KeyType:         types.StringValue(k.KeyType),
		Fingerprint:     stringPointerValue(k.Fingerprint),
		KeyID:           stringPointerValue(k.KeyID),
		PublicKeyPEM:    types.StringValue(k.PublicKeyPEM),
		Algorithm:       types.StringValue(k.Algorithm),
		UIDName:         stringPointerValue(k.UIDName),
		UIDEmail:        stringPointerValue(k.UIDEmail),
		ExpiresAt:       stringPointerValue(k.ExpiresAt),
		IsActive:        types.BoolValue(k.IsActive),
		CreatedAt:       types.StringValue(k.CreatedAt),
		LastUsedAt:      stringPointerValue(k.LastUsedAt),
		RotationTrigger: types.MapNull(types.StringType),
		Revoked:         types.BoolNull(),
		PreviousKeyIDs:  types.ListNull(types.StringType),
	}
}
