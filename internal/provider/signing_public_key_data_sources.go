package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	dschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/nicola-preda/terraform-provider-artifact-keeper/internal/client"
)

var (
	_ datasource.DataSourceWithConfigure = (*signingKeyPublicDataSource)(nil)
	_ datasource.DataSourceWithConfigure = (*repositorySigningPublicKeyDataSource)(nil)
)

func NewSigningKeyPublicDataSource() datasource.DataSource { return &signingKeyPublicDataSource{} }

func NewRepositorySigningPublicKeyDataSource() datasource.DataSource {
	return &repositorySigningPublicKeyDataSource{}
}

type signingKeyPublicDataSource struct {
	client *client.Client
}

type signingKeyPublicDataSourceModel struct {
	ID           types.String `tfsdk:"id"`
	PublicKeyPEM types.String `tfsdk:"public_key_pem"`
}

func (d *signingKeyPublicDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_signing_key_public"
}

func (d *signingKeyPublicDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = dschema.Schema{
		MarkdownDescription: "Reads the public half of a signing key by its UUID, for client keyrings (apt `signed-by`, rpm `gpgkey`, apk keys). Works for keys created outside the configuration too.",
		Attributes: map[string]dschema.Attribute{
			"id":             dschema.StringAttribute{Required: true, MarkdownDescription: "Signing key UUID."},
			"public_key_pem": dschema.StringAttribute{Computed: true, MarkdownDescription: "The public key as Artifact Keeper serves it for client import: an armored OpenPGP block for a `gpg` key, PEM otherwise. Not secret."},
		},
	}
}

func (d *signingKeyPublicDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = configureClient(req.ProviderData, &resp.Diagnostics)
}

func (d *signingKeyPublicDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var cfg signingKeyPublicDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() {
		return
	}
	pem, err := d.client.GetSigningKeyPublic(ctx, cfg.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Error reading signing key public key", err.Error())
		return
	}
	cfg.PublicKeyPEM = types.StringValue(pem)
	resp.Diagnostics.Append(resp.State.Set(ctx, cfg)...)
}

type repositorySigningPublicKeyDataSource struct {
	client *client.Client
}

type repositorySigningPublicKeyDataSourceModel struct {
	ID           types.String `tfsdk:"id"`
	RepositoryID types.String `tfsdk:"repository_id"`
	PublicKeyPEM types.String `tfsdk:"public_key_pem"`
}

func (d *repositorySigningPublicKeyDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_repository_signing_public_key"
}

func (d *repositorySigningPublicKeyDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = dschema.Schema{
		MarkdownDescription: "Reads the public key a repository signs its metadata with: the active key of its signing config, with `sign_metadata` on. Follows rotations without knowing the key's UUID. Fails when the repository has no such key.",
		Attributes: map[string]dschema.Attribute{
			"id":             dschema.StringAttribute{Computed: true, MarkdownDescription: "Same as `repository_id`."},
			"repository_id":  dschema.StringAttribute{Required: true, MarkdownDescription: "Repository UUID."},
			"public_key_pem": dschema.StringAttribute{Computed: true, MarkdownDescription: "The public key as Artifact Keeper serves it for client import: an armored OpenPGP block for a `gpg` key, PEM otherwise. Not secret."},
		},
	}
}

func (d *repositorySigningPublicKeyDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = configureClient(req.ProviderData, &resp.Diagnostics)
}

func (d *repositorySigningPublicKeyDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var cfg repositorySigningPublicKeyDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() {
		return
	}
	pem, err := d.client.GetRepositorySigningPublicKey(ctx, cfg.RepositoryID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Error reading repository signing public key", err.Error())
		return
	}
	cfg.ID = cfg.RepositoryID
	cfg.PublicKeyPEM = types.StringValue(pem)
	resp.Diagnostics.Append(resp.State.Set(ctx, cfg)...)
}
