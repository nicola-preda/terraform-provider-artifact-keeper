package provider

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"math/big"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func testSelfSignedPEM(t *testing.T) string {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "tf-acc-idp"}, NotBefore: time.Now(), NotAfter: time.Now().Add(24 * time.Hour)}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
}

// TestAccReferenceDataSources reads every reference data source against
// objects the test creates, the instance-level ones against the stack itself
func TestAccReferenceDataSources(t *testing.T) {
	if os.Getenv("TF_ACC") == "" {
		t.Skip("acceptance test; set TF_ACC to run")
	}
	testAccPreCheck(t)

	objects := fmt.Sprintf(`
provider "artifactkeeper" {}

resource "artifactkeeper_repository" "r" {
  key       = "tf-acc-ref-repo"
  name      = "tf-acc-ref-repo"
  format    = "generic"
  repo_type = "local"
}

resource "artifactkeeper_service_account" "sa" {
  name = "tf-acc-ref-sa"
}

resource "artifactkeeper_peer" "p" {
  name         = "tf-acc-ref-peer"
  endpoint_url = "https://peer-ref.example.com"
  api_key      = "not-a-real-key"
}

resource "artifactkeeper_sso_oidc" "o" {
  name          = "tf-acc-ref-oidc"
  issuer_url    = "https://idp-ref.example.com"
  client_id     = "tf-acc-ref"
  client_secret = "tf-acc-ref-client-secret"
  is_enabled    = false
}

resource "artifactkeeper_sso_ldap" "l" {
  name         = "tf-acc-ref-ldap"
  server_url   = "ldaps://ldap-ref.example.com:636"
  user_base_dn = "ou=people,dc=example,dc=com"
  user_filter  = "(uid={username})"
  is_enabled   = false
}

resource "artifactkeeper_sso_saml" "s" {
  name        = "tf-acc-ref-saml"
  entity_id   = "https://idp-ref.example.com/saml/metadata"
  sso_url     = "https://idp-ref.example.com/saml/sso"
  certificate = %q
  is_enabled  = false
}
`, testSelfSignedPEM(t))

	lookups := objects + `
data "artifactkeeper_service_account" "sa" {
  name = artifactkeeper_service_account.sa.name
}

data "artifactkeeper_peer" "p" {
  name = artifactkeeper_peer.p.name
}

data "artifactkeeper_sso_oidc" "o" {
  name = artifactkeeper_sso_oidc.o.name
}

data "artifactkeeper_sso_ldap" "l" {
  name = artifactkeeper_sso_ldap.l.name
}

data "artifactkeeper_sso_saml" "s" {
  name = artifactkeeper_sso_saml.s.name
}

data "artifactkeeper_system_config" "c" {}

data "artifactkeeper_storage_backends" "b" {}

data "artifactkeeper_webhook_jwks" "j" {}

data "artifactkeeper_config_export" "e" {
  repositories = [artifactkeeper_repository.r.key]
}
`
	pair := func(kind, attr string) resource.TestCheckFunc {
		return resource.TestCheckResourceAttrPair("data.artifactkeeper_"+kind, attr, "artifactkeeper_"+kind, attr)
	}
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{Config: objects},
			{
				Config: lookups,
				Check: resource.ComposeAggregateTestCheckFunc(
					pair("service_account.sa", "id"),
					pair("service_account.sa", "username"),
					pair("peer.p", "id"),
					pair("peer.p", "endpoint_url"),
					pair("sso_oidc.o", "id"),
					pair("sso_oidc.o", "issuer_url"),
					pair("sso_ldap.l", "id"),
					pair("sso_ldap.l", "server_url"),
					pair("sso_saml.s", "id"),
					pair("sso_saml.s", "entity_id"),
					resource.TestCheckResourceAttr("data.artifactkeeper_system_config.c", "storage_backend", "filesystem"),
					resource.TestCheckResourceAttrSet("data.artifactkeeper_system_config.c", "max_upload_size_bytes"),
					resource.TestCheckResourceAttrSet("data.artifactkeeper_system_config.c", "json"),
					resource.TestCheckResourceAttr("data.artifactkeeper_storage_backends.b", "backends.0", "filesystem"),
					resource.TestCheckResourceAttrWith("data.artifactkeeper_webhook_jwks.j", "jwks", func(v string) error {
						if !strings.HasPrefix(v, `{"keys":[`) {
							return fmt.Errorf("jwks = %s", v)
						}
						return nil
					}),
					resource.TestCheckResourceAttrWith("data.artifactkeeper_config_export.e", "document", func(v string) error {
						if !strings.Contains(v, `"tf-acc-ref-repo"`) {
							return fmt.Errorf("export lacks the repository: %s", v)
						}
						return nil
					}),
				),
			},
		},
	})
}
