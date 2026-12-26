package client

import (
	"context"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

// The zip goes up as the multipart field "file", and a shed request resends
// the whole body
func TestInstallPluginFromZipMultipart(t *testing.T) {
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/v1/plugins/install/zip" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		mt, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || mt != "multipart/form-data" {
			t.Fatalf("content type %q: %v", r.Header.Get("Content-Type"), err)
		}
		part, err := multipart.NewReader(r.Body, params["boundary"]).NextPart()
		if err != nil {
			t.Fatal(err)
		}
		data, _ := io.ReadAll(part)
		if part.FormName() != "file" || part.FileName() != "demo.zip" || string(data) != "PK-zip-bytes" {
			t.Errorf("part %q %q %q", part.FormName(), part.FileName(), data)
		}
		if atomic.AddInt32(&calls, 1) == 1 {
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte(`{"plugin_id":"p1","name":"demo","version":"1.0.0","format_key":"demo"}`))
	}))
	defer srv.Close()
	c, err := New(Config{Endpoint: srv.URL, Token: "x"})
	if err != nil {
		t.Fatal(err)
	}
	inst, err := c.InstallPluginFromZip(context.Background(), "demo.zip", []byte("PK-zip-bytes"))
	if err != nil {
		t.Fatal(err)
	}
	if inst.PluginID != "p1" || inst.FormatKey != "demo" || atomic.LoadInt32(&calls) != 2 {
		t.Errorf("install = %+v after %d calls", inst, calls)
	}
}
