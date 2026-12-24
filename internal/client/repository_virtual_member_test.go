package client

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestVirtualMemberCalls(t *testing.T) {
	var bodies []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/repositories/virt/members":
			var b map[string]any
			_ = json.NewDecoder(r.Body).Decode(&b)
			bodies = append(bodies, b)
			_, _ = w.Write([]byte(`{"member_repo_id":"r1","member_repo_key":"a","priority":3}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/repositories/virt/members":
			_, _ = w.Write([]byte(`{"members":[{"member_repo_id":"r1","member_repo_key":"a","priority":3}]}`))
		case r.Method == http.MethodDelete && r.URL.Path == "/api/v1/repositories/virt/members/a%2Fb":
			_, _ = w.Write([]byte(`{}`))
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.EscapedPath())
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	c, err := New(Config{Endpoint: srv.URL, Token: "x"})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	p := int64(7)
	if _, err := c.AddVirtualMember(ctx, "virt", "a", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := c.AddVirtualMember(ctx, "virt", "a", &p); err != nil {
		t.Fatal(err)
	}
	if _, ok := bodies[0]["priority"]; ok {
		t.Errorf("priority sent when unset: %v", bodies[0])
	}
	if bodies[1]["priority"] != float64(7) {
		t.Errorf("priority = %v, want 7", bodies[1]["priority"])
	}

	m, err := c.GetVirtualMember(ctx, "virt", "a")
	if err != nil || m.Priority != 3 || m.MemberRepoID != "r1" {
		t.Errorf("GetVirtualMember = %+v, %v", m, err)
	}
	if _, err := c.GetVirtualMember(ctx, "virt", "gone"); !IsNotFound(err) {
		t.Errorf("missing member: err = %v, want not found", err)
	}
	if err := c.RemoveVirtualMember(ctx, "virt", "a/b"); err != nil {
		t.Errorf("RemoveVirtualMember escapes the key: %v", err)
	}
}
