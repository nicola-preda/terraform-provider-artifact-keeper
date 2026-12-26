package provider

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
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
	_ resource.Resource                = (*repositoryMcpPinResource)(nil)
	_ resource.ResourceWithConfigure   = (*repositoryMcpPinResource)(nil)
	_ resource.ResourceWithImportState = (*repositoryMcpPinResource)(nil)
)

func NewRepositoryMcpPinResource() resource.Resource { return &repositoryMcpPinResource{} }

type repositoryMcpPinResource struct {
	client *client.Client
}

type repositoryMcpPinModel struct {
	ID            types.String `tfsdk:"id"`
	RepositoryKey types.String `tfsdk:"repository_key"`
	Name          types.String `tfsdk:"name"`
	Version       types.String `tfsdk:"version"`
	Reason        types.String `tfsdk:"reason"`
	CatalogID     types.String `tfsdk:"catalog_id"`
	Status        types.String `tfsdk:"status"`
}

// defaultMcpPinReason is what Artifact Keeper records when a pin carries no reason
const defaultMcpPinReason = "pinned version approved"

func (r *repositoryMcpPinResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_repository_mcp_pin"
}

func (r *repositoryMcpPinResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	replace := []planmodifier.String{stringplanmodifier.RequiresReplace()}
	keep := []planmodifier.String{stringplanmodifier.UseStateForUnknown()}
	resp.Schema = schema.Schema{
		MarkdownDescription: "Pins one version of an MCP server in a Remote MCP repository's catalog (`POST /api/v1/repositories/{key}/mcp/catalog/pins`): that `name@version` is approved and ingested, the name's other versions keep the name's decision. The name must already be in the catalog (a catalog sync or a seed puts it there), a pin never adds one. Destroying it reopens the pin for review, Artifact Keeper has no pin delete. A pin someone blocks or reopens drops out of state and the next apply pins it again, a pinned version whose upstream content changed stays in state with `status` `review` and a warning, so a changed package is never approved again without a review. Repository administrator.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Catalog row id of the pin, also accepted by the approve, block and reopen decisions.",
				PlanModifiers:       keep,
			},
			"repository_key": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Key of the Remote MCP repository. Changing this forces a new pin.",
				PlanModifiers:       replace,
			},
			"name": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Full server name, `namespace/name` (`io.github.acme/weather`). Changing this forces a new pin.",
				Validators:          []validator.String{stringvalidator.RegexMatches(regexp.MustCompile(`^[^/]+/[^/]+$`), "must be namespace/name")},
				PlanModifiers:       replace,
			},
			"version": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "A concrete version (`1.2.0`), `latest` is refused. Changing this forces a new pin.",
				Validators:          []validator.String{stringvalidator.NoneOf("latest")},
				PlanModifiers:       replace,
			},
			"reason": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "Why the version is approved, kept with the decision and in the audit log. Changing it pins again with the new reason.",
			},
			"catalog_id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Catalog id of the server name.",
				PlanModifiers:       keep,
			},
			"status": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "`approved` while the pin holds, `review` once the version's upstream content changed.",
				PlanModifiers:       keep,
			},
		},
	}
}

func (r *repositoryMcpPinResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = configureClient(req.ProviderData, &resp.Diagnostics)
}

func (r *repositoryMcpPinResource) pin(ctx context.Context, plan *repositoryMcpPinModel) error {
	res, err := r.client.PinMcpServerVersion(ctx, plan.RepositoryKey.ValueString(), plan.Name.ValueString(), plan.Version.ValueString(), plan.Reason.ValueStringPointer())
	if err != nil {
		return err
	}
	p := res.Item.Pin(plan.Version.ValueString())
	if p == nil {
		return fmt.Errorf("pin of %s@%s is missing from the answer", plan.Name.ValueString(), plan.Version.ValueString())
	}
	plan.ID = types.StringValue(p.ID)
	plan.CatalogID = types.StringValue(res.Item.ID)
	plan.Status = types.StringValue(p.Status)
	if res.IngestError != nil {
		return ingestDeferred(*res.IngestError)
	}
	return nil
}

// ingestDeferred is an approval whose ingest waits for the next catalog sync
type ingestDeferred string

func (e ingestDeferred) Error() string { return string(e) }

func (r *repositoryMcpPinResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan repositoryMcpPinModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	r.apply(ctx, &plan, &resp.Diagnostics)
	if !resp.Diagnostics.HasError() {
		resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
	}
}

func (r *repositoryMcpPinResource) apply(ctx context.Context, plan *repositoryMcpPinModel, diags interface {
	AddError(string, string)
	AddWarning(string, string)
}) {
	err := r.pin(ctx, plan)
	if d, ok := err.(ingestDeferred); ok {
		diags.AddWarning("MCP server version pinned, ingest deferred", fmt.Sprintf("%s@%s is approved, but Artifact Keeper could not ingest it yet, the next catalog sync retries: %s", plan.Name.ValueString(), plan.Version.ValueString(), string(d)))
		return
	}
	if err != nil {
		diags.AddError("Error pinning MCP server version", err.Error())
	}
}

func (r *repositoryMcpPinResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state repositoryMcpPinModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	item, err := r.client.GetMcpCatalogServer(ctx, state.RepositoryKey.ValueString(), state.Name.ValueString())
	if err != nil {
		if client.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Error reading MCP catalog", err.Error())
		return
	}
	p := item.Pin(state.Version.ValueString())
	drifted := p != nil && len(p.ContentDrift) > 0 && string(p.ContentDrift) != "null"
	if p == nil || (p.Status != "approved" && !drifted) {
		resp.State.RemoveResource(ctx)
		return
	}
	if drifted {
		resp.Diagnostics.AddWarning("Pinned MCP server version changed upstream",
			fmt.Sprintf("The upstream document of %s@%s changed after it was ingested, Artifact Keeper put the pin back to %s. Review it in the MCP catalog, Terraform does not approve it again.", state.Name.ValueString(), state.Version.ValueString(), p.Status))
	}
	state.ID = types.StringValue(p.ID)
	state.CatalogID = types.StringValue(item.ID)
	state.Status = types.StringValue(p.Status)
	if p.EvaluationReason != nil && (!state.Reason.IsNull() || *p.EvaluationReason != defaultMcpPinReason) {
		state.Reason = types.StringValue(*p.EvaluationReason)
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}

// Update pins again, only reason changes in place
func (r *repositoryMcpPinResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan repositoryMcpPinModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	r.apply(ctx, &plan, &resp.Diagnostics)
	if !resp.Diagnostics.HasError() {
		resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
	}
}

func (r *repositoryMcpPinResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state repositoryMcpPinModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if _, err := r.client.DecideMcpCatalogRow(ctx, state.RepositoryKey.ValueString(), state.ID.ValueString(), "reopen", nil); err != nil && !client.IsNotFound(err) {
		resp.Diagnostics.AddError("Error reopening MCP pin", err.Error())
	}
}

// ImportState takes `<repository_key>/<namespace>/<name>@<version>`
func (r *repositoryMcpPinResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	key, rest, ok := strings.Cut(req.ID, "/")
	at := strings.LastIndex(rest, "@")
	if !ok || key == "" || at <= 0 || at == len(rest)-1 || !strings.Contains(rest[:at], "/") {
		resp.Diagnostics.AddError("Invalid import ID", fmt.Sprintf("want <repository_key>/<namespace>/<name>@<version>, got %q", req.ID))
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("repository_key"), key)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("name"), rest[:at])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("version"), rest[at+1:])...)
}
