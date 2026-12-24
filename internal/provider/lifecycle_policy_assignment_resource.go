package provider

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/nicola-preda/terraform-provider-artifact-keeper/internal/client"
)

var (
	_ resource.Resource                = (*lifecyclePolicyAssignmentResource)(nil)
	_ resource.ResourceWithConfigure   = (*lifecyclePolicyAssignmentResource)(nil)
	_ resource.ResourceWithImportState = (*lifecyclePolicyAssignmentResource)(nil)
)

func NewLifecyclePolicyAssignmentResource() resource.Resource {
	return &lifecyclePolicyAssignmentResource{}
}

type lifecyclePolicyAssignmentResource struct {
	client *client.Client
}

type lifecyclePolicyAssignmentResourceModel struct {
	ID           types.String `tfsdk:"id"`
	PolicyID     types.String `tfsdk:"policy_id"`
	RepositoryID types.String `tfsdk:"repository_id"`
}

func (r *lifecyclePolicyAssignmentResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_lifecycle_policy_assignment"
}

func (r *lifecyclePolicyAssignmentResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Assigns one repository to a lifecycle policy, so a repository's own module can attach it to a shared policy. Leave `repository_ids` unset on that `artifactkeeper_lifecycle_policy`: a configured `repository_ids` is authoritative and removes assignments it does not list. A global policy (`applies_to_all`) takes no assignments. Destroying the last assignment leaves the policy dormant, it then cleans up nothing. Changing either id detaches the old assignment and attaches the new one.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "`<policy_id>/<repository_id>`.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"policy_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "UUID of the lifecycle policy.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"repository_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "UUID of the repository.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
		},
	}
}

func (r *lifecyclePolicyAssignmentResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = configureClient(req.ProviderData, &resp.Diagnostics)
}

func (r *lifecyclePolicyAssignmentResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan lifecyclePolicyAssignmentResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	policyID, repoID := plan.PolicyID.ValueString(), plan.RepositoryID.ValueString()
	if _, err := r.client.AttachLifecyclePolicyRepository(ctx, policyID, repoID); err != nil {
		resp.Diagnostics.AddError("Error assigning lifecycle policy", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, lifecycleAssignmentModel(policyID, repoID))...)
}

func (r *lifecyclePolicyAssignmentResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state lifecyclePolicyAssignmentResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	policyID, repoID := state.PolicyID.ValueString(), state.RepositoryID.ValueString()
	policy, err := r.client.GetLifecyclePolicy(ctx, policyID)
	if err != nil {
		if client.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Error reading lifecycle policy assignment", err.Error())
		return
	}
	if !slices.Contains(policy.RepositoryIDs, repoID) {
		resp.State.RemoveResource(ctx)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, lifecycleAssignmentModel(policyID, repoID))...)
}

// Never runs: both attributes force replacement
func (r *lifecyclePolicyAssignmentResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan lifecyclePolicyAssignmentResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
}

func (r *lifecyclePolicyAssignmentResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state lifecyclePolicyAssignmentResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.DetachLifecyclePolicyRepository(ctx, state.PolicyID.ValueString(), state.RepositoryID.ValueString()); err != nil && !client.IsNotFound(err) {
		resp.Diagnostics.AddError("Error detaching lifecycle policy", err.Error())
	}
}

func (r *lifecyclePolicyAssignmentResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	policyID, repoID, ok := strings.Cut(req.ID, "/")
	if !ok || policyID == "" || repoID == "" {
		resp.Diagnostics.AddError("Unexpected import identifier", fmt.Sprintf("Expected \"<policy_id>/<repository_id>\", got: %q", req.ID))
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, lifecycleAssignmentModel(policyID, repoID))...)
}

func lifecycleAssignmentModel(policyID, repoID string) lifecyclePolicyAssignmentResourceModel {
	return lifecyclePolicyAssignmentResourceModel{
		ID:           types.StringValue(policyID + "/" + repoID),
		PolicyID:     types.StringValue(policyID),
		RepositoryID: types.StringValue(repoID),
	}
}
