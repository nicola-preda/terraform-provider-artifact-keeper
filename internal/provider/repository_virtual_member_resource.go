package provider

import (
	"context"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/nicola-preda/terraform-provider-artifact-keeper/internal/client"
)

var (
	_ resource.Resource                = (*repositoryVirtualMemberResource)(nil)
	_ resource.ResourceWithConfigure   = (*repositoryVirtualMemberResource)(nil)
	_ resource.ResourceWithImportState = (*repositoryVirtualMemberResource)(nil)
)

func NewRepositoryVirtualMemberResource() resource.Resource {
	return &repositoryVirtualMemberResource{}
}

type repositoryVirtualMemberResource struct {
	client *client.Client
}

type repositoryVirtualMemberResourceModel struct {
	ID            types.String `tfsdk:"id"`
	RepositoryKey types.String `tfsdk:"repository_key"`
	MemberKey     types.String `tfsdk:"member_key"`
	Priority      types.Int64  `tfsdk:"priority"`
	MemberRepoID  types.String `tfsdk:"member_repo_id"`
}

func (r *repositoryVirtualMemberResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_repository_virtual_member"
}

func (r *repositoryVirtualMemberResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "One member of a virtual repository, so members can be added from several modules. Do not combine it with `members` on the same `artifactkeeper_repository`: `members` is authoritative and removes members it does not list. Changing any attribute removes the member and adds it again.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "`<repository_key>/<member_key>`.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"repository_key": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Key of the virtual repository.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"member_key": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Key of the member repository, of the same format as the virtual one.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"priority": schema.Int64Attribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "Resolution priority, lower resolves first. Omitted, the server places the member after the current ones.",
				PlanModifiers:       []planmodifier.Int64{int64planmodifier.UseStateForUnknown(), int64planmodifier.RequiresReplace()},
			},
			"member_repo_id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "UUID of the member repository.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
		},
	}
}

func (r *repositoryVirtualMemberResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = configureClient(req.ProviderData, &resp.Diagnostics)
}

func (r *repositoryVirtualMemberResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan repositoryVirtualMemberResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var priority *int64
	if !plan.Priority.IsNull() && !plan.Priority.IsUnknown() {
		priority = plan.Priority.ValueInt64Pointer()
	}
	key := plan.RepositoryKey.ValueString()
	m, err := r.client.AddVirtualMember(ctx, key, plan.MemberKey.ValueString(), priority)
	if err != nil {
		resp.Diagnostics.AddError("Error adding virtual repository member", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, virtualMemberToModel(key, m))...)
}

func (r *repositoryVirtualMemberResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state repositoryVirtualMemberResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	key := state.RepositoryKey.ValueString()
	m, err := r.client.GetVirtualMember(ctx, key, state.MemberKey.ValueString())
	if err != nil {
		if client.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Error reading virtual repository member", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, virtualMemberToModel(key, m))...)
}

// Never runs: every configurable attribute forces replacement
func (r *repositoryVirtualMemberResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan repositoryVirtualMemberResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
}

func (r *repositoryVirtualMemberResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state repositoryVirtualMemberResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.RemoveVirtualMember(ctx, state.RepositoryKey.ValueString(), state.MemberKey.ValueString()); err != nil && !client.IsNotFound(err) {
		resp.Diagnostics.AddError("Error removing virtual repository member", err.Error())
	}
}

func (r *repositoryVirtualMemberResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	key, member, ok := strings.Cut(req.ID, "/")
	if !ok || key == "" || member == "" {
		resp.Diagnostics.AddError("Unexpected import identifier", fmt.Sprintf("Expected \"<repository_key>/<member_key>\", got: %q", req.ID))
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), req.ID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("repository_key"), key)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("member_key"), member)...)
}

func virtualMemberToModel(key string, m *client.VirtualMember) repositoryVirtualMemberResourceModel {
	return repositoryVirtualMemberResourceModel{
		ID:            types.StringValue(key + "/" + m.MemberRepoKey),
		RepositoryKey: types.StringValue(key),
		MemberKey:     types.StringValue(m.MemberRepoKey),
		Priority:      types.Int64Value(int64(m.Priority)),
		MemberRepoID:  types.StringValue(m.MemberRepoID),
	}
}
