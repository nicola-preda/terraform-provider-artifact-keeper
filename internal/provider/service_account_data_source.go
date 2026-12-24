package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	dschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/nicola-preda/terraform-provider-artifact-keeper/internal/client"
)

var _ datasource.DataSourceWithConfigure = (*serviceAccountDataSource)(nil)

func NewServiceAccountDataSource() datasource.DataSource { return &serviceAccountDataSource{} }

type serviceAccountDataSource struct {
	client *client.Client
}

type serviceAccountDataSourceModel struct {
	Name        types.String `tfsdk:"name"`
	ID          types.String `tfsdk:"id"`
	Username    types.String `tfsdk:"username"`
	DisplayName types.String `tfsdk:"display_name"`
	IsActive    types.Bool   `tfsdk:"is_active"`
	CreatedAt   types.String `tfsdk:"created_at"`
	UpdatedAt   types.String `tfsdk:"updated_at"`
}

func (d *serviceAccountDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_service_account"
}

func (d *serviceAccountDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = dschema.Schema{
		MarkdownDescription: "Looks up an existing service account by the name it was created with, resolving the UUID (`id`) you pass to `service_account_token`, `permission` and group memberships. Inactive accounts are found too.",
		Attributes: map[string]dschema.Attribute{
			"name":         dschema.StringAttribute{Required: true, MarkdownDescription: "Name the account was created with (`deploy` finds `svc-deploy`), or its full `svc-` username."},
			"id":           dschema.StringAttribute{Computed: true, MarkdownDescription: "Service account (user) UUID."},
			"username":     dschema.StringAttribute{Computed: true, MarkdownDescription: "Username, `svc-` plus the name."},
			"display_name": dschema.StringAttribute{Computed: true},
			"is_active":    dschema.BoolAttribute{Computed: true},
			"created_at":   dschema.StringAttribute{Computed: true},
			"updated_at":   dschema.StringAttribute{Computed: true},
		},
	}
}

func (d *serviceAccountDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = configureClient(req.ProviderData, &resp.Diagnostics)
}

func (d *serviceAccountDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var cfg serviceAccountDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() {
		return
	}
	accounts, err := d.client.ListServiceAccounts(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Error reading service account", err.Error())
		return
	}
	sa, err := findOne(accounts, "service account", serviceAccountUsername(cfg.Name.ValueString()), func(a client.ServiceAccount) string { return a.Username })
	if err != nil {
		resp.Diagnostics.AddError("Error reading service account", err.Error())
		return
	}
	cfg.ID = types.StringValue(sa.ID)
	cfg.Username = types.StringValue(sa.Username)
	cfg.DisplayName = stringPointerValue(sa.DisplayName)
	cfg.IsActive = types.BoolValue(sa.IsActive)
	cfg.CreatedAt = types.StringValue(sa.CreatedAt)
	cfg.UpdatedAt = types.StringValue(sa.UpdatedAt)
	resp.Diagnostics.Append(resp.State.Set(ctx, cfg)...)
}
