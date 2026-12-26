package provider

import (
	"archive/zip"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

const accPluginManifest = `[plugin]
name = "tf-acc-zip"
version = "0.1.0"

[format]
key = "tf-acc-zip"
display_name = "tf acc zip"
extensions = [".tfacc"]
`

// accPluginZip writes a plugin package with the given files
func accPluginZip(t *testing.T, name string, files map[string][]byte) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	w := zip.NewWriter(f)
	for n, data := range files {
		fw, err := w.Create(n)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := fw.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return p
}

// TestAccPluginZip uploads plugin packages the server unpacks and checks: one
// without plugin.wasm and one whose module is not a WASM component. Both are
// refused by the server's own package validation, which shows the multipart
// upload arrives intact. A real install needs a component built against the
// server's WIT, which this suite does not build
func TestAccPluginZip(t *testing.T) {
	if os.Getenv("TF_ACC") == "" {
		t.Skip("acceptance test; set TF_ACC to run")
	}
	testAccPreCheck(t)
	noWasm := accPluginZip(t, "no-wasm.zip", map[string][]byte{"plugin.toml": []byte(accPluginManifest)})
	coreModule := accPluginZip(t, "core-module.zip", map[string][]byte{
		"plugin.toml": []byte(accPluginManifest),
		"plugin.wasm": {0x00, 0x61, 0x73, 0x6d, 0x01, 0x00, 0x00, 0x00},
	})
	config := func(zip string) string {
		return fmt.Sprintf(`
provider "artifactkeeper" {}

resource "artifactkeeper_plugin" "z" {
  source_zip = %q
  enabled    = true
}
`, zip)
	}
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{Config: config(noWasm), ExpectError: regexp.MustCompile(`missing required\s+plugin\.wasm`)},
			{Config: config(coreModule), ExpectError: regexp.MustCompile(`Invalid WASM\s+component`)},
		},
	})
}
