package provider

import (
	"context"
	"regexp"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/mapplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/nicola-preda/terraform-provider-artifact-keeper/internal/client"
)

var (
	_ resource.Resource                = (*mcpNamespaceProofResource)(nil)
	_ resource.ResourceWithConfigure   = (*mcpNamespaceProofResource)(nil)
	_ resource.ResourceWithImportState = (*mcpNamespaceProofResource)(nil)
)

func NewMcpNamespaceProofResource() resource.Resource { return &mcpNamespaceProofResource{} }

type mcpNamespaceProofResource struct {
	client *client.Client
}

type mcpNamespaceProofModel struct {
	ID         types.String `tfsdk:"id"`
	Namespace  types.String `tfsdk:"namespace"`
	Method     types.String `tfsdk:"method"`
	Domain     types.String `tfsdk:"domain"`
	Status     types.String `tfsdk:"status"`
	LastError  types.String `tfsdk:"last_error"`
	VerifiedAt types.String `tfsdk:"verified_at"`
	CreatedAt  types.String `tfsdk:"created_at"`
	Challenge  types.Map    `tfsdk:"challenge"`
}

func (r *mcpNamespaceProofResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_mcp_namespace_proof"
}

func (r *mcpNamespaceProofResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	replace := []planmodifier.String{stringplanmodifier.RequiresReplace()}
	keep := []planmodifier.String{stringplanmodifier.UseStateForUnknown()}
	resp.Schema = schema.Schema{
		MarkdownDescription: "A proof of control over the domain behind an MCP namespace (Artifact Keeper 1.12). Creating it returns a `challenge` to publish as a DNS TXT record (`dns`) or at a well-known URL (`http`), which a DNS or web resource can consume. Verifying is a runtime action (`POST /api/v1/admin/mcp/namespace-proofs/{id}/verify` or the web UI), `status` reports the outcome on the next refresh. Instance administrator.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Proof UUID.",
				PlanModifiers:       keep,
			},
			"namespace": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Reverse-DNS namespace, lowercase (`com.acme`). Changing this forces a new proof.",
				Validators: []validator.String{stringvalidator.RegexMatches(
					regexp.MustCompile(`^[a-z0-9-]+(\.[a-z0-9-]+)+$`), "must be a lowercase reverse-DNS namespace such as com.acme")},
				PlanModifiers: replace,
			},
			"method": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "`dns` or `http`. Changing this forces a new proof.",
				Validators:          []validator.String{stringvalidator.OneOf("dns", "http")},
				PlanModifiers:       replace,
			},
			"domain": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "The domain the namespace names (labels reversed).",
				PlanModifiers:       keep,
			},
			"status": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "`pending`, `verified` or `failed`.",
			},
			"last_error": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Why the last check failed, if it did.",
			},
			"verified_at": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "When the proof last verified.",
			},
			"created_at": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "RFC 3339 creation timestamp.",
				PlanModifiers:       keep,
			},
			"challenge": schema.MapAttribute{
				Computed:            true,
				ElementType:         types.StringType,
				MarkdownDescription: "What to publish: `type`, `name` and `value` of a TXT record for `dns`, `url` and `content` for `http`.",
				PlanModifiers:       []planmodifier.Map{mapplanmodifier.UseStateForUnknown()},
			},
		},
	}
}

func (r *mcpNamespaceProofResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = configureClient(req.ProviderData, &resp.Diagnostics)
}

func (r *mcpNamespaceProofResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan mcpNamespaceProofModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	p, err := r.client.CreateMcpNamespaceProof(ctx, plan.Namespace.ValueString(), plan.Method.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Error creating MCP namespace proof", err.Error())
		return
	}
	m, diags := mcpNamespaceProofToModel(ctx, p)
	resp.Diagnostics.Append(diags...)
	resp.Diagnostics.Append(resp.State.Set(ctx, m)...)
}

func (r *mcpNamespaceProofResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state mcpNamespaceProofModel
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
	m, diags := mcpNamespaceProofToModel(ctx, p)
	resp.Diagnostics.Append(diags...)
	resp.Diagnostics.Append(resp.State.Set(ctx, m)...)
}

// Update is never reached: both inputs force a new proof.
func (r *mcpNamespaceProofResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	resp.Diagnostics.Append(resp.State.Set(ctx, req.Plan.Raw)...)
}

func (r *mcpNamespaceProofResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state mcpNamespaceProofModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.DeleteMcpNamespaceProof(ctx, state.ID.ValueString()); err != nil && !client.IsNotFound(err) {
		resp.Diagnostics.AddError("Error deleting MCP namespace proof", err.Error())
	}
}

func (r *mcpNamespaceProofResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func mcpNamespaceProofToModel(ctx context.Context, p *client.McpNamespaceProof) (mcpNamespaceProofModel, diag.Diagnostics) {
	challenge, diags := stringMapValue(ctx, p.Challenge)
	return mcpNamespaceProofModel{
		ID:         types.StringValue(p.ID),
		Namespace:  types.StringValue(p.Namespace),
		Method:     types.StringValue(p.Method),
		Domain:     types.StringValue(p.Domain),
		Status:     types.StringValue(p.Status),
		LastError:  stringPointerValue(p.LastError),
		VerifiedAt: stringPointerValue(p.VerifiedAt),
		CreatedAt:  types.StringValue(p.CreatedAt),
		Challenge:  challenge,
	}, diags
}
