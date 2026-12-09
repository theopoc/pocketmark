package server

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"pocketmark/internal/store"
)

func TestListLinksPageSize(t *testing.T) {
	a := newTestServer(t, "", false)
	for i := 0; i < 25; i++ {
		if _, err := a.Store.Create(context.Background(), store.Link{URL: fmt.Sprintf("https://example.org/size/%d", i)}); err != nil {
			t.Fatal(err)
		}
	}
	get := func(path string) store.Page {
		t.Helper()
		w := request(a, "GET", path, "", true, nil)
		requireStatus(t, w, 200)
		var out store.Page
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	if p := get("/api/links"); p.PageSize != store.DefaultPageSize || len(p.Links) != 25 {
		t.Fatalf("default page size: %+v", p)
	}
	if p := get("/api/links?pageSize=20&page=2"); p.PageSize != 20 || p.Page != 2 || p.Total != 25 || len(p.Links) != 5 {
		t.Fatalf("custom page size: %+v", p)
	}
	if p := get("/api/links?pageSize=200"); p.PageSize != 200 || len(p.Links) != 25 {
		t.Fatalf("maximum page size: %+v", p)
	}
	for _, raw := range []string{"", "0", "-5", "201", "abc", "1e3"} {
		w := request(a, "GET", "/api/links?pageSize="+raw, "", true, nil)
		requireStatus(t, w, 400)
		if !strings.Contains(w.Body.String(), "pageSize") {
			t.Fatalf("pageSize=%s: unexpected error %s", raw, w.Body.String())
		}
	}
}
