package provider

import (
	"context"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/nicola-preda/terraform-provider-artifact-keeper/internal/client"
)

var (
	_ resource.Resource                = (*ssoOidcGroupResource)(nil)
	_ resource.ResourceWithConfigure   = (*ssoOidcGroupResource)(nil)
	_ resource.ResourceWithImportState = (*ssoOidcGroupResource)(nil)
)

func NewSsoOidcGroupResource() resource.Resource { return &ssoOidcGroupResource{} }

type ssoOidcGroupResource struct {
	client *client.Client
}

type ssoOidcGroupModel struct {
	ID             types.String `tfsdk:"id"`
	ProviderID     types.String `tfsdk:"provider_id"`
	Name           types.String `tfsdk:"name"`
	ExternalSource types.String `tfsdk:"external_source"`
}

func (r *ssoOidcGroupResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_sso_oidc_group"
}

func (r *ssoOidcGroupResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	replace := []planmodifier.String{stringplanmodifier.RequiresReplace()}
	resp.Schema = schema.Schema{
		MarkdownDescription: "A group owned by an OIDC provider, created ahead of the first login that carries it, so permissions can be granted to it in the same apply. Logins reuse it and the provider manages its members, so `artifactkeeper_group_membership` cannot. The provider needs `map_groups_to_groups = true`. Destroying the resource deletes the group.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Group UUID, usable as a permission `principal_id`.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"provider_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "ID of the `artifactkeeper_sso_oidc` provider that owns the group. Changing this forces a new group.",
				PlanModifiers:       replace,
			},
			"name": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Group name exactly as the IdP sends it in the groups claim. Changing this forces a new group.",
				PlanModifiers:       replace,
			},
			"external_source": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Always `oidc`.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
		},
	}
}

func (r *ssoOidcGroupResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = configureClient(req.ProviderData, &resp.Diagnostics)
}

func (r *ssoOidcGroupResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan ssoOidcGroupModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	g, err := r.client.PreprovisionOidcGroup(ctx, plan.ProviderID.ValueString(), plan.Name.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Error creating OIDC group", err.Error())
		return
	}
	plan.ID = types.StringValue(g.ID)
	plan.ExternalSource = types.StringValue(g.ExternalSource)
	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
}

func (r *ssoOidcGroupResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state ssoOidcGroupModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	g, err := r.client.GetGroup(ctx, state.ID.ValueString())
	if err != nil {
		if client.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Error reading OIDC group", err.Error())
		return
	}
	state.Name = types.StringValue(g.Name)
	state.ExternalSource = stringPointerValue(g.ExternalSource)
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}

// Update is never reached: both inputs force a new group.
func (r *ssoOidcGroupResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	resp.Diagnostics.Append(resp.State.Set(ctx, req.Plan.Raw)...)
}

func (r *ssoOidcGroupResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state ssoOidcGroupModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.DeleteGroup(ctx, state.ID.ValueString()); err != nil && !client.IsNotFound(err) {
		resp.Diagnostics.AddError("Error deleting OIDC group", err.Error())
	}
}

// ImportState takes `<provider_id>/<group_id>`: the group read does not name
// its provider.
func (r *ssoOidcGroupResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	providerID, groupID, ok := strings.Cut(req.ID, "/")
	if !ok || providerID == "" || groupID == "" {
		resp.Diagnostics.AddError("Invalid import ID", fmt.Sprintf("expected <provider_id>/<group_id>, got %q", req.ID))
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("provider_id"), providerID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), groupID)...)
}
