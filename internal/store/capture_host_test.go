package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"testing"

	"pocketmark/internal/capture"
	"pocketmark/internal/pgtest"
)

func claim(t *testing.T, s *Store) int64 {
	t.Helper()
	l, err := s.Next(context.Background())
	if err != nil {
		t.Fatalf("claim: %v", err)
	}
	return l.ID
}

func TestCaptureHostNormalization(t *testing.T) {
	s := testStore(t)
	for raw, want := range map[string]string{
		"https://Example.COM/a":              "example.com",
		"http://user:p%40ss@example.com:81/": "example.com",
		"https://[::1]:8443/x":               "[::1]",
		"https://example.com?q":              "example.com",
		"HTTPS://example.com#f":              "example.com",
		"not a url":                          "",
	} {
		var got string
		if err := s.db.QueryRow("SELECT capture_host($1)", raw).Scan(&got); err != nil || got != want {
			t.Errorf("capture_host(%q) = %q, %v; want %q", raw, got, err, want)
		}
	}
}

func TestNextRunsOneCapturePerHost(t *testing.T) {
	ctx := context.Background()
	s := testStore(t)
	a1 := createLink(t, s, Link{URL: "https://a.example/1"})
	a2 := createLink(t, s, Link{URL: "https://A.example:443/2"})
	b1 := createLink(t, s, Link{URL: "https://b.example/1"})

	first, err := s.Next(ctx)
	if err != nil || first.ID != a1 {
		t.Fatalf("first claim: %+v %v", first, err)
	}
	// a.example is busy: the next worker takes another host.
	if got := claim(t, s); got != b1 {
		t.Fatalf("second claim %d, want %d", got, b1)
	}
	if _, err := s.Next(ctx); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("claimed a busy host: %v", err)
	}
	if err := s.Finish(ctx, first, capture.Result{Title: "A"}, nil); err != nil {
		t.Fatal(err)
	}
	if got := claim(t, s); got != a2 {
		t.Fatalf("claim after finish %d, want %d", got, a2)
	}

	// An expired reservation belongs to a vanished worker: it no longer keeps its
	// host busy, and is itself reclaimable.
	b2 := createLink(t, s, Link{URL: "https://b.example/2"})
	if _, err := s.db.Exec("UPDATE links SET capture_until=now() WHERE id=$1", b1); err != nil {
		t.Fatal(err)
	}
	if got := claim(t, s); got != b1 {
		t.Fatalf("expired reservation not reclaimed: %d", got)
	}
	if _, err := s.Next(ctx); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("claimed %d while b.example runs", b2)
	}
}

func TestConcurrentClaimsAcrossProcessesKeepOneCapturePerHost(t *testing.T) {
	path := filepath.Join(t.TempDir(), "claims.db")
	stores := make([]*Store, 2)
	for i := range stores {
		s, err := openTestStore(t, path)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = s.Close() })
		stores[i] = s
	}
	for i := range 6 {
		createLink(t, stores[0], Link{URL: fmt.Sprintf("https://same.example/%d", i)})
	}
	createLink(t, stores[0], Link{URL: "https://other.example/"})

	var mu sync.Mutex
	var claimed []string
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Go(func() {
			l, err := stores[i%2].Next(context.Background())
			if errors.Is(err, sql.ErrNoRows) {
				return
			}
			if err != nil {
				t.Error(err)
				return
			}
			mu.Lock()
			claimed = append(claimed, l.URL)
			mu.Unlock()
		})
	}
	wg.Wait()
	if len(claimed) != 2 {
		t.Fatalf("want one claim per host, got %v", claimed)
	}
}

func TestCaptureHostUpgradeKeepsQueueAcrossRestart(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	uri := pgtest.URL(t, dir)
	db, err := sql.Open("pgx", uri)
	if err != nil {
		t.Fatal(err)
	}
	// A schema 9 database with one running and one queued capture of a host.
	_, err = db.Exec(initialSchema + challengeSchema + sessionAddressSchema + backupSchema + aiTagSchema + readerArchiveSchema + aiProviderSchema + captureQueueSchema + aiTagPromptSchema + `
CREATE TABLE pocketmark_migrations(version integer PRIMARY KEY);
INSERT INTO pocketmark_migrations VALUES (1),(2),(3),(4),(5),(6),(7),(8),(9);
INSERT INTO links(url,title,status,capture_until,created_at,updated_at) VALUES('https://legacy.example/run','run','processing',now()+interval '1 hour','2026-01-01T00:00:00Z','2026-01-01T00:00:00Z');
INSERT INTO links(url,title,created_at,updated_at) VALUES('https://legacy.example/next','next','2026-01-01T00:00:00Z','2026-01-01T00:00:00Z');`)
	if closeErr := db.Close(); closeErr != nil {
		t.Fatal(closeErr)
	}
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		s, err := Open(uri, dir)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = s.Next(ctx); !errors.Is(err, sql.ErrNoRows) {
			t.Fatalf("legacy running host claimed again: %v", err)
		}
		if err = s.Close(); err != nil {
			t.Fatal(err)
		}
	}
	s, err := Open(uri, dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	if _, err = s.db.Exec("UPDATE links SET capture_until=now()-interval '1 second' WHERE status='processing'"); err != nil {
		t.Fatal(err)
	}
	if l, err := s.Next(ctx); err != nil || l.URL != "https://legacy.example/run" {
		t.Fatalf("interrupted legacy capture: %+v %v", l, err)
	}
}
