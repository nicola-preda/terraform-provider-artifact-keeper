package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	dschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/nicola-preda/terraform-provider-artifact-keeper/internal/client"
)

var (
	_ datasource.DataSource              = (*repositoryDataSource)(nil)
	_ datasource.DataSourceWithConfigure = (*repositoryDataSource)(nil)
)

func NewRepositoryDataSource() datasource.DataSource { return &repositoryDataSource{} }

type repositoryDataSource struct {
	client *client.Client
}

func (d *repositoryDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_repository"
}

func (d *repositoryDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = dschema.Schema{
		MarkdownDescription: "Looks up an existing repository by its key.",
		Attributes: map[string]dschema.Attribute{
			"key":                                    dschema.StringAttribute{Required: true, MarkdownDescription: "Repository key to look up."},
			"id":                                     dschema.StringAttribute{Computed: true},
			"name":                                   dschema.StringAttribute{Computed: true},
			"description":                            dschema.StringAttribute{Computed: true},
			"format":                                 dschema.StringAttribute{Computed: true},
			"repo_type":                              dschema.StringAttribute{Computed: true},
			"is_public":                              dschema.BoolAttribute{Computed: true},
			"visibility":                             dschema.StringAttribute{Computed: true, MarkdownDescription: "Who may read the repository: `public`, `internal` or `private`."},
			"allow_public_with_upstream_credentials": dschema.BoolAttribute{Computed: true, MarkdownDescription: "Whether a public repository was accepted with upstream credentials."},
			"repodata_depth":                         dschema.Int64Attribute{Computed: true, MarkdownDescription: "RPM repodata directory depth, if set."},
			"oci_trusted_bearer_realms":              dschema.ListAttribute{ElementType: types.StringType, Computed: true, MarkdownDescription: "Write-only; never returned by the API."},
			"npm_virtual_isolate_hosted_names":       dschema.BoolAttribute{Computed: true, MarkdownDescription: "Write-only; never returned by the API."},
			"virtual_metadata_partial":               dschema.BoolAttribute{Computed: true, MarkdownDescription: "Write-only; never returned by the API."},
			"allow_anonymous_access":                 dschema.BoolAttribute{Computed: true},
			"storage_used_bytes":                     dschema.Int64Attribute{Computed: true},
			"quota_bytes":                            dschema.Int64Attribute{Computed: true},
			"upstream_url":                           dschema.StringAttribute{Computed: true},
			"upstream_auth_type":                     dschema.StringAttribute{Computed: true},
			"upstream_auth_configured":               dschema.BoolAttribute{Computed: true},
			"created_at":                             dschema.StringAttribute{Computed: true},
			"updated_at":                             dschema.StringAttribute{Computed: true},
			"members": dschema.ListAttribute{
				Computed:            true,
				ElementType:         types.StringType,
				MarkdownDescription: "For `virtual` repositories: ordered member repository keys. Null for non-virtual repositories.",
			},
			"promotion_only":      dschema.BoolAttribute{Computed: true, MarkdownDescription: "Whether direct uploads are rejected (promotion-only)."},
			"versioning_enabled":  dschema.BoolAttribute{Computed: true, MarkdownDescription: "Whether first-class artifact versioning is enabled."},
			"project_id":          dschema.StringAttribute{Computed: true, MarkdownDescription: "UUID of the assigned project, if any."},
			"has_trusted_gpg_key": dschema.BoolAttribute{Computed: true, MarkdownDescription: "Whether a trusted upstream GPG public key is configured."},
			"custom_user_agent":   dschema.StringAttribute{Computed: true, MarkdownDescription: "Custom outbound User-Agent, if set."},
			"apt_origin":          dschema.StringAttribute{Computed: true, MarkdownDescription: "Custom APT Release Origin, if set."},
			"apt_label":           dschema.StringAttribute{Computed: true, MarkdownDescription: "Custom APT Release Label, if set."},
			"apt_release_version": dschema.StringAttribute{Computed: true, MarkdownDescription: "Custom APT Release Version, if set."},
			"apt_description":     dschema.StringAttribute{Computed: true, MarkdownDescription: "Custom APT Release Description, if set."},
			"storage_backend":     dschema.StringAttribute{Computed: true, MarkdownDescription: "Storage backend that holds the repository's content (`filesystem`, `s3`, `azure`, `gcs`). Null before Artifact Keeper 1.11.0."},
			// Write-only on the resource; never returned by the API, so always null here.
			"trusted_gpg_key":                dschema.StringAttribute{Computed: true, Sensitive: true, MarkdownDescription: "Write-only; never returned (see `has_trusted_gpg_key`)."},
			"format_key":                     dschema.StringAttribute{Computed: true, MarkdownDescription: "Write-only; not returned by the API."},
			"index_upstream_url":             dschema.StringAttribute{Computed: true, MarkdownDescription: "Write-only; not returned by the API."},
			"pypi_upstream_index_path":       dschema.StringAttribute{Computed: true, MarkdownDescription: "Write-only; not returned by the API."},
			"quarantine_enabled":             dschema.BoolAttribute{Computed: true, MarkdownDescription: "Whether the quarantine hold is enabled, if set."},
			"quarantine_duration_minutes":    dschema.Int64Attribute{Computed: true, MarkdownDescription: "Quarantine hold duration in minutes, if set."},
			"curation_enabled":               dschema.BoolAttribute{Computed: true, MarkdownDescription: "Whether curation-rule enforcement is on for this repository."},
			"curation_default_action":        dschema.StringAttribute{Computed: true, MarkdownDescription: "Curation stance when no rule matches (`allow` or `review`)."},
			"curation_allow_unverified":      dschema.BoolAttribute{Computed: true, MarkdownDescription: "Write-only; never returned by the API."},
			"npm_allowed_name_patterns":      dschema.ListAttribute{Computed: true, ElementType: types.StringType, MarkdownDescription: "Allowed npm full-name glob patterns, if set."},
			"repodata_mode":                  dschema.StringAttribute{Computed: true, MarkdownDescription: "Local RPM repodata production mode (`precomputed` or `on_request`)."},
			"virtual_member_fallback":        dschema.StringAttribute{Computed: true, MarkdownDescription: "Virtual member fallback (`available` or `strict`)."},
			"curation_source_repository_key": dschema.StringAttribute{Computed: true, MarkdownDescription: "Write-only, the API reports `curation_source_repo_id`."},
			"curation_source_repo_id":        dschema.StringAttribute{Computed: true, MarkdownDescription: "UUID of the Remote a staging repository's curation sync ingests from, if linked."},
			"composer_upstream_search":       dschema.BoolAttribute{Computed: true, MarkdownDescription: "Composer Remote: whether `search.json` is forwarded to the upstream."},
			"generic_forwarded_query_params": dschema.SetAttribute{Computed: true, ElementType: types.StringType, MarkdownDescription: "Generic Remote: query parameter names forwarded to the upstream."},
			"debian": dschema.SingleNestedAttribute{
				Computed:            true,
				MarkdownDescription: "Debian remote proxy filter, if set.",
				Attributes: map[string]dschema.Attribute{
					"distribution_paths":       dschema.ListAttribute{Computed: true, ElementType: types.StringType},
					"components":               dschema.ListAttribute{Computed: true, ElementType: types.StringType},
					"architectures":            dschema.ListAttribute{Computed: true, ElementType: types.StringType},
					"include_source_packages":  dschema.BoolAttribute{Computed: true},
					"flat_repository":          dschema.BoolAttribute{Computed: true},
					"verify_upstream_metadata": dschema.BoolAttribute{Computed: true},
					"upstream_gpg_key_id":      dschema.StringAttribute{Computed: true},
					"metadata_strategy":        dschema.StringAttribute{Computed: true},
					"package_fetch_strategy":   dschema.StringAttribute{Computed: true},
					"package_queries":          dschema.ListAttribute{Computed: true, ElementType: types.StringType},
					"allow_encoded_separators": dschema.BoolAttribute{Computed: true},
				},
			},
		},
	}
	for k, v := range mcpDataSourceAttributes() {
		resp.Schema.Attributes[k] = v
	}
}

func (d *repositoryDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = configureClient(req.ProviderData, &resp.Diagnostics)
}

func (d *repositoryDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var cfg repositoryResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() {
		return
	}
	repo, err := d.client.GetRepository(ctx, cfg.Key.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Error reading repository", err.Error())
		return
	}
	// repositoryResourceModel matches this data source's schema, so reuse the mapper.
	model, diags := repositoryToModel(ctx, repo)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	if repo.RepoType == "virtual" {
		members, err := d.client.GetVirtualMembers(ctx, repo.Key)
		if err != nil {
			resp.Diagnostics.AddError("Error reading virtual repository members", err.Error())
			return
		}
		keys := make([]string, len(members))
		for i, m := range members {
			keys[i] = m.MemberRepoKey
		}
		lv, d := types.ListValueFrom(ctx, types.StringType, keys)
		resp.Diagnostics.Append(d...)
		if resp.Diagnostics.HasError() {
			return
		}
		model.Members = lv
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, model)...)
}
