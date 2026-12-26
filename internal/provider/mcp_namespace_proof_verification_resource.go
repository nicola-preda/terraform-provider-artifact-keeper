package provider

import (
	"context"
	"fmt"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/mapplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/nicola-preda/terraform-provider-artifact-keeper/internal/client"
)

var (
	_ resource.Resource                = (*mcpNamespaceProofVerificationResource)(nil)
	_ resource.ResourceWithConfigure   = (*mcpNamespaceProofVerificationResource)(nil)
	_ resource.ResourceWithImportState = (*mcpNamespaceProofVerificationResource)(nil)
)

func NewMcpNamespaceProofVerificationResource() resource.Resource {
	return &mcpNamespaceProofVerificationResource{}
}

type mcpNamespaceProofVerificationResource struct {
	client *client.Client
}

type mcpNamespaceProofVerificationModel struct {
	ID           types.String `tfsdk:"id"`
	ProofID      types.String `tfsdk:"proof_id"`
	Triggers     types.Map    `tfsdk:"triggers"`
	RetryTimeout types.String `tfsdk:"retry_timeout"`
	Namespace    types.String `tfsdk:"namespace"`
	Status       types.String `tfsdk:"status"`
	VerifiedAt   types.String `tfsdk:"verified_at"`
}

// proofVerifyInterval is the pause between two checks while retry_timeout lasts
var proofVerifyInterval = 10 * time.Second

const defaultProofRetryTimeout = "2m"

func (r *mcpNamespaceProofVerificationResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_mcp_namespace_proof_verification"
}

func (r *mcpNamespaceProofVerificationResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	keep := []planmodifier.String{stringplanmodifier.UseStateForUnknown()}
	resp.Schema = schema.Schema{
		MarkdownDescription: "Verifies an `artifactkeeper_mcp_namespace_proof` once its challenge is published (`POST /api/v1/admin/mcp/namespace-proofs/{id}/verify`), and fails the apply when the check fails, `last_error` from Artifact Keeper says why. Put it after the DNS or web resource that publishes the challenge with `depends_on`, the challenge only exists once the proof is created, so the proof cannot verify itself in the same apply. A proof that stops verifying (Artifact Keeper marks it `failed` when a re-check no longer finds the record) drops out of state, and the next apply verifies again. Destroying it changes nothing in Artifact Keeper. Instance administrator.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Same as `proof_id`.",
				PlanModifiers:       keep,
			},
			"proof_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "UUID of the proof to verify (`artifactkeeper_mcp_namespace_proof.<name>.id`). Changing this verifies the new proof.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"triggers": schema.MapAttribute{
				ElementType:         types.StringType,
				Optional:            true,
				MarkdownDescription: "Arbitrary values that verify the proof again when they change, for example the published record's value.",
				PlanModifiers:       []planmodifier.Map{mapplanmodifier.RequiresReplace()},
			},
			"retry_timeout": schema.StringAttribute{
				Optional:            true,
				Computed:            true,
				Default:             stringdefault.StaticString(defaultProofRetryTimeout),
				MarkdownDescription: "How long to keep checking while the record propagates, as a Go duration (`30s`, `5m`). Checks run every 10 seconds. `0s` checks once. Defaults to `2m`.",
				Validators:          []validator.String{durationValidator{}},
			},
			"namespace": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "The proof's namespace.",
				PlanModifiers:       keep,
			},
			"status": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "`verified` once the check passed.",
				PlanModifiers:       keep,
			},
			"verified_at": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "When the proof verified.",
				PlanModifiers:       keep,
			},
		},
	}
}

func (r *mcpNamespaceProofVerificationResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = configureClient(req.ProviderData, &resp.Diagnostics)
}

func (r *mcpNamespaceProofVerificationResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan mcpNamespaceProofVerificationModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	timeout, _ := time.ParseDuration(plan.RetryTimeout.ValueString())
	deadline := time.Now().Add(timeout)
	id := plan.ProofID.ValueString()
	for {
		p, err := r.client.VerifyMcpNamespaceProof(ctx, id)
		if err != nil {
			resp.Diagnostics.AddError("Error verifying MCP namespace proof", err.Error())
			return
		}
		if p.Status == "verified" {
			plan.ID = types.StringValue(p.ID)
			plan.Namespace = types.StringValue(p.Namespace)
			plan.Status = types.StringValue(p.Status)
			plan.VerifiedAt = stringPointerValue(p.VerifiedAt)
			resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
			return
		}
		if time.Now().Add(proofVerifyInterval).After(deadline) {
			reason := "no reason given"
			if p.LastError != nil {
				reason = *p.LastError
			}
			resp.Diagnostics.AddAttributeError(path.Root("proof_id"), "MCP namespace proof did not verify",
				fmt.Sprintf("Artifact Keeper could not verify the %s proof of %s (status %s): %s. Check that the challenge is published, then apply again.", p.Method, p.Namespace, p.Status, reason))
			return
		}
		select {
		case <-ctx.Done():
			resp.Diagnostics.AddError("Error verifying MCP namespace proof", ctx.Err().Error())
			return
		case <-time.After(proofVerifyInterval):
		}
	}
}

func (r *mcpNamespaceProofVerificationResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state mcpNamespaceProofVerificationModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	p, err := r.client.GetMcpNamespaceProof(ctx, state.ID.ValueString())
	if err != nil {
		if client.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Error reading MCP namespace proof", err.Error())
		return
	}
	if p.Status != "verified" {
		resp.State.RemoveResource(ctx)
		return
	}
	state.ProofID = types.StringValue(p.ID)
	state.Namespace = types.StringValue(p.Namespace)
	state.Status = types.StringValue(p.Status)
	state.VerifiedAt = stringPointerValue(p.VerifiedAt)
	if state.RetryTimeout.IsNull() {
		state.RetryTimeout = types.StringValue(defaultProofRetryTimeout)
	}
	if state.Triggers.IsNull() || state.Triggers.IsUnknown() {
		state.Triggers = types.MapNull(types.StringType)
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}

// Update only takes a new retry_timeout, everything else replaces
func (r *mcpNamespaceProofVerificationResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan mcpNamespaceProofVerificationModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
}

func (r *mcpNamespaceProofVerificationResource) Delete(context.Context, resource.DeleteRequest, *resource.DeleteResponse) {
}

func (r *mcpNamespaceProofVerificationResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("triggers"), types.MapNull(types.StringType))...)
}

// durationValidator accepts a Go duration that is not negative
type durationValidator struct{}

func (durationValidator) Description(context.Context) string {
	return "must be a Go duration such as 30s or 5m"
}

func (v durationValidator) MarkdownDescription(ctx context.Context) string { return v.Description(ctx) }

func (v durationValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	if d, err := time.ParseDuration(req.ConfigValue.ValueString()); err != nil || d < 0 {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid duration", fmt.Sprintf("%q %s", req.ConfigValue.ValueString(), v.Description(ctx)))
	}
}
