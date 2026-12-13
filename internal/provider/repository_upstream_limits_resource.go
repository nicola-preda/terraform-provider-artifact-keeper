package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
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
	_ resource.Resource                = (*repositoryUpstreamLimitsResource)(nil)
	_ resource.ResourceWithConfigure   = (*repositoryUpstreamLimitsResource)(nil)
	_ resource.ResourceWithImportState = (*repositoryUpstreamLimitsResource)(nil)
)

func NewRepositoryUpstreamLimitsResource() resource.Resource {
	return &repositoryUpstreamLimitsResource{}
}

type repositoryUpstreamLimitsResource struct {
	client *client.Client
}

type repositoryUpstreamLimitsResourceModel struct {
	ID             types.String `tfsdk:"id"`
	RepositoryKey  types.String `tfsdk:"repository_key"`
	MaxObjectBytes types.Int64  `tfsdk:"max_object_bytes"`
	BytesPerDay    types.Int64  `tfsdk:"bytes_per_day"`
}

func (r *repositoryUpstreamLimitsResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_repository_upstream_limits"
}

func (r *repositoryUpstreamLimitsResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Upstream transfer limits of a Remote repository (Artifact Keeper 1.13): the largest object it reads from its upstream and a daily byte budget. Cached content keeps serving when a limit is hit. Both limits are written together, an unset one is no limit. Repository administrator. Destroying the resource removes both limits.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Equal to `repository_key`.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"repository_key": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Key of the Remote repository. Changing this forces a new resource.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"max_object_bytes": schema.Int64Attribute{
				Optional:            true,
				MarkdownDescription: "Largest object, in bytes, read from the upstream, metadata included. A larger one answers `502 UPSTREAM_OBJECT_TOO_LARGE`. Unset is no limit.",
				Validators:          []validator.Int64{int64validator.AtLeast(1)},
			},
			"bytes_per_day": schema.Int64Attribute{
				Optional:            true,
				MarkdownDescription: "Bytes the repository may read from its upstream per UTC day. Once spent, a request that needs the upstream answers `429 UPSTREAM_BUDGET_EXCEEDED` until the next UTC midnight. Unset is no budget.",
				Validators:          []validator.Int64{int64validator.AtLeast(1)},
			},
		},
	}
}

func (r *repositoryUpstreamLimitsResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = configureClient(req.ProviderData, &resp.Diagnostics)
}

func (r *repositoryUpstreamLimitsResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan repositoryUpstreamLimitsResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	out, err := r.client.SetUpstreamLimits(ctx, plan.RepositoryKey.ValueString(), upstreamLimitsFromModel(plan))
	if err != nil {
		resp.Diagnostics.AddError("Error setting repository upstream limits", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, upstreamLimitsToModel(plan.RepositoryKey.ValueString(), out))...)
}

func (r *repositoryUpstreamLimitsResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state repositoryUpstreamLimitsResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	out, err := r.client.GetUpstreamLimits(ctx, state.RepositoryKey.ValueString())
	if err != nil {
		if client.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Error reading repository upstream limits", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, upstreamLimitsToModel(state.RepositoryKey.ValueString(), out))...)
}

func (r *repositoryUpstreamLimitsResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan repositoryUpstreamLimitsResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	out, err := r.client.SetUpstreamLimits(ctx, plan.RepositoryKey.ValueString(), upstreamLimitsFromModel(plan))
	if err != nil {
		resp.Diagnostics.AddError("Error updating repository upstream limits", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, upstreamLimitsToModel(plan.RepositoryKey.ValueString(), out))...)
}

// An empty PUT clears both limits.
func (r *repositoryUpstreamLimitsResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state repositoryUpstreamLimitsResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if _, err := r.client.SetUpstreamLimits(ctx, state.RepositoryKey.ValueString(), client.UpstreamLimits{}); err != nil && !client.IsNotFound(err) {
		resp.Diagnostics.AddError("Error removing repository upstream limits", err.Error())
	}
}

func (r *repositoryUpstreamLimitsResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("repository_key"), req, resp)
}

func upstreamLimitsFromModel(m repositoryUpstreamLimitsResourceModel) client.UpstreamLimits {
	return client.UpstreamLimits{
		MaxObjectBytes: optionalInt64(m.MaxObjectBytes),
		BytesPerDay:    optionalInt64(m.BytesPerDay),
	}
}

func upstreamLimitsToModel(key string, l *client.UpstreamLimits) repositoryUpstreamLimitsResourceModel {
	return repositoryUpstreamLimitsResourceModel{
		ID:             types.StringValue(key),
		RepositoryKey:  types.StringValue(key),
		MaxObjectBytes: int64PointerValue(l.MaxObjectBytes),
		BytesPerDay:    int64PointerValue(l.BytesPerDay),
	}
}
