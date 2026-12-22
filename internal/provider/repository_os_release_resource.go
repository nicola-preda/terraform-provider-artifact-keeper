package provider

import (
	"context"
	"regexp"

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

var osReleasePattern = regexp.MustCompile(`^[a-z]+:[0-9a-z.]+$`)

var (
	_ resource.Resource                = (*repositoryOsReleaseResource)(nil)
	_ resource.ResourceWithConfigure   = (*repositoryOsReleaseResource)(nil)
	_ resource.ResourceWithImportState = (*repositoryOsReleaseResource)(nil)
)

func NewRepositoryOsReleaseResource() resource.Resource {
	return &repositoryOsReleaseResource{}
}

type repositoryOsReleaseResource struct {
	client *client.Client
}

type repositoryOsReleaseResourceModel struct {
	ID            types.String `tfsdk:"id"`
	RepositoryKey types.String `tfsdk:"repository_key"`
	OsRelease     types.String `tfsdk:"os_release"`
}

func (r *repositoryOsReleaseResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_repository_os_release"
}

func (r *repositoryOsReleaseResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Distribution release the packages of a hosted Debian, RPM or Alpine repository are graded on (Artifact Keeper 1.13.3). A security policy with `block_unscanned` refuses an operating-system package whose release the scanner cannot establish, so set this on a hosted OS repository that uses one. It applies to scans from now on, rescan the repository to regrade what is stored. Repository administrator, a locked scan policy or a release past its end of life needs an instance administrator. Destroying the resource clears the setting.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Equal to `repository_key`.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"repository_key": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Key of a hosted (`local` or `staging`) Debian, RPM or Alpine repository. Changing this forces a new resource.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"os_release": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "`<id>:<version>`, for example `debian:12` or `ubuntu:24.04` on Debian, `rhel:9`, `fedora:41` or `amzn:2023` on RPM, `alpine:3.22` or `alpine:edge` on Alpine. The server refuses a release its scanner has no advisory feed for.",
				Validators:          []validator.String{stringvalidator.RegexMatches(osReleasePattern, "must be <id>:<version>, e.g. debian:12")},
			},
		},
	}
}

func (r *repositoryOsReleaseResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = configureClient(req.ProviderData, &resp.Diagnostics)
}

func (r *repositoryOsReleaseResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan repositoryOsReleaseResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	out, err := r.client.SetOsRelease(ctx, plan.RepositoryKey.ValueString(), plan.OsRelease.ValueStringPointer())
	if err != nil {
		resp.Diagnostics.AddError("Error setting repository OS release", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, osReleaseToModel(plan.RepositoryKey.ValueString(), out))...)
}

func (r *repositoryOsReleaseResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan repositoryOsReleaseResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	out, err := r.client.SetOsRelease(ctx, plan.RepositoryKey.ValueString(), plan.OsRelease.ValueStringPointer())
	if err != nil {
		resp.Diagnostics.AddError("Error updating repository OS release", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, osReleaseToModel(plan.RepositoryKey.ValueString(), out))...)
}

func (r *repositoryOsReleaseResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state repositoryOsReleaseResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	out, err := r.client.GetOsRelease(ctx, state.RepositoryKey.ValueString())
	if err != nil {
		if client.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Error reading repository OS release", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, osReleaseToModel(state.RepositoryKey.ValueString(), out))...)
}

func (r *repositoryOsReleaseResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state repositoryOsReleaseResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if _, err := r.client.SetOsRelease(ctx, state.RepositoryKey.ValueString(), nil); err != nil && !client.IsNotFound(err) {
		resp.Diagnostics.AddError("Error clearing repository OS release", err.Error())
	}
}

func (r *repositoryOsReleaseResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("repository_key"), req, resp)
}

func osReleaseToModel(key string, o *client.OsRelease) repositoryOsReleaseResourceModel {
	return repositoryOsReleaseResourceModel{
		ID:            types.StringValue(key),
		RepositoryKey: types.StringValue(key),
		OsRelease:     stringPointerValue(o.OsRelease),
	}
}
