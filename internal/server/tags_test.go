package server

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"pocketmark/internal/store"
)

func TestBrowseAllTagsBeyondSidebarLimit(t *testing.T) {
	a := newTestServer(t, "", false)
	for batch := 0; batch < 7; batch++ {
		tags := []string{"shared"}
		for i := batch * 30; i < (batch+1)*30 && i < 205; i++ {
			tags = append(tags, fmt.Sprintf("tag-%03d", i))
		}
		if _, err := a.Store.Create(context.Background(), store.Link{URL: fmt.Sprintf("https://example.org/%d", batch), Tags: tags}); err != nil {
			t.Fatal(err)
		}
	}
	type result struct {
		Tags []struct {
			Name  string
			Count int
		}
		Total int
	}
	get := func(path string) result {
		t.Helper()
		w := request(a, "GET", path, "", true, nil)
		requireStatus(t, w, 200)
		var out result
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	requireStatus(t, request(a, "GET", "/api/tags/browse", "", false, nil), 401)
	all := get("/api/tags/browse")
	if all.Total != 206 || len(all.Tags) != 206 || all.Tags[0].Name != "shared" || all.Tags[0].Count != 7 || all.Tags[205].Name != "tag-204" {
		t.Fatalf("directory is not complete: total=%d len=%d", all.Total, len(all.Tags))
	}
	found := get("/api/tags/browse?q=TAG-20")
	if found.Total != 5 || found.Tags[4].Name != "tag-204" || found.Tags[4].Count != 1 {
		t.Fatalf("unexpected search: %+v", found)
	}
	if empty := get("/api/tags/browse?q=%25"); empty.Total != 0 || len(empty.Tags) != 0 {
		t.Fatalf("wildcard treated as pattern: %+v", empty)
	}
	w := request(a, "GET", "/api/tags", "", true, nil)
	var sidebar []any
	requireStatus(t, w, 200)
	if err := json.Unmarshal(w.Body.Bytes(), &sidebar); err != nil || len(sidebar) != 200 {
		t.Fatal("sidebar contract changed")
	}
	for _, path := range []string{"/api/tags/browse?q=" + strings.Repeat("x", 513)} {
		requireStatus(t, request(a, "GET", path, "", true, nil), 400)
	}
}

func TestTagDirectoryGroupsByInitial(t *testing.T) {
	a := newTestServer(t, "", false)
	tags := []string{"zebra", "Zinc", "écriture", "123", "日本語"}
	for i := 0; i < 85; i++ {
		tags = append(tags, fmt.Sprintf("alpha-%03d", i))
	}
	for start := 0; start < len(tags); start += 30 {
		end := min(start+30, len(tags))
		if _, err := a.Store.Create(context.Background(), store.Link{URL: fmt.Sprintf("https://example.org/index/%d", start), Tags: tags[start:end]}); err != nil {
			t.Fatal(err)
		}
	}
	type result struct {
		Tags []struct {
			Name, Letter string
			Count        int
		}
		Groups []struct {
			Letter string
			Count  int
		}
		Total int
	}
	get := func(path string) result {
		t.Helper()
		w := request(a, "GET", path, "", true, nil)
		requireStatus(t, w, 200)
		var out result
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	all := get("/api/tags/browse")
	if all.Total != 90 || len(all.Tags) != 90 || len(all.Groups) != 3 || all.Groups[0].Letter != "A" || all.Groups[0].Count != 85 || all.Groups[1].Letter != "Z" || all.Groups[1].Count != 2 || all.Groups[2].Letter != "#" || all.Groups[2].Count != 3 {
		t.Fatalf("unexpected groups: %+v", all.Groups)
	}
	if all.Tags[85].Letter != "Z" || all.Tags[85].Name != "zebra" || all.Tags[87].Letter != "#" || all.Tags[89].Letter != "#" {
		t.Fatalf("initials out of order: %+v", all.Tags[84:])
	}
	filtered := get("/api/tags/browse?q=z")
	if filtered.Total != 2 || len(filtered.Groups) != 1 || filtered.Groups[0].Letter != "Z" || filtered.Groups[0].Count != 2 {
		t.Fatalf("letter counts did not follow search: %+v", filtered)
	}
}
