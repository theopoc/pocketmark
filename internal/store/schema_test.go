package store

import (
	"bytes"
	"context"
	"database/sql"
	"path/filepath"
	"pocketmark/internal/capture"
	"pocketmark/internal/pgtest"
	"strings"
	"sync"
	"testing"
)

func TestOpenInitializesPersistenceAndPreservesAcrossRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "library.db")
	s, err := openTestStore(t, path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if s != nil {
			s.Close()
		}
	})
	ctx := context.Background()
	state, err := s.SetupStatus(ctx)
	if err != nil || !state.SetupRequired || state.PasswordEnabled {
		t.Fatalf("fresh setup: %+v (%v)", state, err)
	}
	account := Account{Username: "owner", Salt: "persisted salt", Hash: "persisted password hash"}
	if created, err := s.CreateAccount(ctx, account); err != nil || !created {
		t.Fatalf("setup: %t (%v)", created, err)
	}
	key, err := s.CreateScopedAPIKey(ctx, "Floccus", strings.Repeat("a", 64), "full", 0)
	if err != nil {
		t.Fatal(err)
	}
	id := createLink(t, s, Link{URL: "https://example.com/keep", Notes: "Personal note", Tags: []string{"kept"}, Favorite: true})
	claimed, err := s.Next(ctx)
	if err != nil || claimed.ID != id {
		t.Fatalf("capture: %+v (%v)", claimed, err)
	}
	if err := s.Finish(ctx, claimed, capture.Result{Title: "Captured title", Description: "Description", Content: "Captured text", HTML: []byte("<p>Automatic capture</p>")}, nil); err != nil {
		t.Fatal(err)
	}
	asset, err := s.SaveAsset(ctx, Asset{LinkID: id, Name: "page.html", MediaType: "text/html", Kind: "html"}, strings.NewReader("<p>Uploaded page</p>"))
	if err != nil {
		t.Fatal(err)
	}
	fileID, file, err := s.CreateFile(ctx, Link{URL: "pocketmark-file:" + strings.Repeat("b", 64), Title: "Manual"}, Asset{Name: "manual.pdf", MediaType: "application/pdf", Kind: "pdf"}, strings.NewReader("%PDF-1.7\nManual"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.DAVLock(ctx, "client", true); err != nil {
		t.Fatal(err)
	}
	var before bytes.Buffer
	snapshot, err := s.WriteDAVSnapshot(ctx, &before)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.ConfirmDAVRead(ctx, "client", snapshot.Revision); err != nil {
		t.Fatal(err)
	}
	if err = s.StageDAV(ctx, "client", bytes.NewReader(before.Bytes())); err != nil {
		t.Fatal(err)
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = openTestStore(t, path)
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.Account(ctx)
	if err != nil || got != account {
		t.Fatalf("account after restart: %+v (%v)", got, err)
	}
	state, err = s.SetupStatus(ctx)
	if err != nil || state.SetupRequired || !state.PasswordEnabled {
		t.Fatalf("setup after restart: %+v (%v)", state, err)
	}
	keys, err := s.APIKeys(ctx)
	if err != nil || len(keys) != 1 || keys[0] != key || !apiKeyAuthenticates(t, s, ctx, strings.Repeat("a", 64)) {
		t.Fatalf("keys after restart: %+v (%v)", keys, err)
	}
	link, err := s.Get(ctx, id)
	if err != nil || link.Notes != "Personal note" || !link.Favorite || len(link.Tags) != 1 || link.Tags[0] != "kept" || link.Content != "Captured text" {
		t.Fatalf("bookmark after restart: %+v (%v)", link, err)
	}
	for assetID, expected := range map[int64]string{asset.ID: "<p>Uploaded page</p>", file.ID: "%PDF-1.7\nManual"} {
		var body bytes.Buffer
		if err = s.WriteAsset(ctx, assetID, &body); err != nil || body.String() != expected {
			t.Fatalf("asset %d: %q (%v)", assetID, body.String(), err)
		}
	}
	if fileLink, err := s.Get(ctx, fileID); err != nil || fileLink.Status != "ready" || fileLink.Type != "file" {
		t.Fatalf("file after restart: %+v (%v)", fileLink, err)
	}
	var after bytes.Buffer
	next, err := s.WriteDAVSnapshot(ctx, &after)
	if err != nil || snapshot.ETag != next.ETag || snapshot.Revision != next.Revision || !bytes.Equal(before.Bytes(), after.Bytes()) {
		t.Fatalf("DAV snapshot changed: %+v (%v)", next, err)
	}
	var staged bytes.Buffer
	temp, err := s.WriteDAVTemp(ctx, "client", &staged)
	if err != nil || !bytes.Equal(staged.Bytes(), before.Bytes()) {
		t.Fatalf("DAV staging lost (%v)", err)
	}
	if err = s.ApplyDAV(ctx, "client", bytes.NewReader(staged.Bytes()), snapshot.ETag, temp.ETag); err != nil {
		t.Fatalf("DAV lease did not survive restart: %v", err)
	}
}

func TestOpenRollsBackFailedSchemaInitialization(t *testing.T) {
	path := filepath.Join(t.TempDir(), "broken.db")
	legacy, err := sql.Open("pgx", pgtest.URL(t, path))
	if err != nil {
		t.Fatal(err)
	}
	defer legacy.Close()
	// A malformed feature schema fails after base/account/attachment creation.
	if _, err = legacy.Exec("CREATE TABLE dav_revision(id INTEGER PRIMARY KEY,value INTEGER)"); err != nil {
		t.Fatal(err)
	}
	s, err := openTestStore(t, path)
	if err == nil || s != nil {
		if s != nil {
			s.Close()
		}
		t.Fatal("malformed schema was accepted")
	}
	for _, table := range []string{"links", "account_setup", "account", "api_tokens", "assets"} {
		var count int
		if err = legacy.QueryRow("SELECT count(*) FROM information_schema.tables WHERE table_schema='public' AND table_name=$1", table).Scan(&count); err != nil || count != 0 {
			t.Fatalf("partial schema %s: %d (%v)", table, count, err)
		}
	}
	if _, err = legacy.Exec("DROP TABLE dav_revision"); err != nil {
		t.Fatal(err)
	}
	s, err = openTestStore(t, path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	state, err := s.SetupStatus(context.Background())
	if err != nil || !state.SetupRequired {
		t.Fatalf("fresh setup after retry: %+v (%v)", state, err)
	}
}

func TestReaderArchiveUpgradeAndRecaptureAcrossRestart(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	uri := pgtest.URL(t, dir)
	db, err := sql.Open("pgx", uri)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(initialSchema + challengeSchema + sessionAddressSchema + backupSchema + aiTagSchema + `
CREATE TABLE pocketmark_migrations(version integer PRIMARY KEY);
INSERT INTO pocketmark_migrations VALUES (1),(2),(3),(4),(5);
INSERT INTO links(url,title,created_at,updated_at,status,archive)
VALUES('https://example.test/old','Original',utc_timestamp_text(),utc_timestamp_text(),'ready',convert_to('original','UTF8'));`)
	db.Close()
	if err != nil {
		t.Fatal(err)
	}
	s, err := Open(uri, dir)
	if err != nil {
		t.Fatal(err)
	}
	if b, err := s.ArticleArchive(ctx, 1); err != nil || string(b) != "original" {
		t.Fatalf("legacy reading copy: %q %v", b, err)
	}
	if err = s.Queue(ctx, 1); err != nil {
		t.Fatal(err)
	}
	job, err := s.Next(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Finish(ctx, job, capture.Result{HTML: []byte("original"), ReaderHTML: []byte("illustrated")}, nil); err != nil {
		t.Fatal(err)
	}
	s.Close()
	s, err = Open(uri, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if b, err := s.Archive(ctx, 1); err != nil || string(b) != "original" {
		t.Fatalf("original after restart: %q %v", b, err)
	}
	if b, err := s.ArticleArchive(ctx, 1); err != nil || string(b) != "illustrated" {
		t.Fatalf("reading copy after restart: %q %v", b, err)
	}
	if err = s.Queue(ctx, 1); err != nil {
		t.Fatal(err)
	}
	job, err = s.Next(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Finish(ctx, job, capture.Result{HTML: []byte("new image URL"), ReaderHTML: []byte("illustrated")}, nil); err != nil {
		t.Fatal(err)
	}
	if b, err := s.ArticleArchive(ctx, 1); err != nil || string(b) != "illustrated" {
		t.Fatalf("lost identical image on recapture: %q %v", b, err)
	}
	// SQL issued by already-running schema 5 replicas during a rolling upgrade.
	if _, err = s.db.Exec("UPDATE links SET archive=$1 WHERE id=1", []byte("recaptured")); err != nil {
		t.Fatal(err)
	}
	if b, err := s.ArticleArchive(ctx, 1); err != nil || string(b) != "recaptured" {
		t.Fatalf("stale reading copy after legacy capture: %q %v", b, err)
	}
	if _, err = s.db.Exec("UPDATE links SET reader_archive=$1 WHERE id=1", []byte("updated reading copy")); err != nil {
		t.Fatal(err)
	}
	if _, err = s.db.Exec("UPDATE links SET archive=NULL, url='https://example.test/legacy-edit' WHERE id=1"); err != nil {
		t.Fatal(err)
	}
	if _, err = s.ArticleArchive(ctx, 1); err != sql.ErrNoRows {
		t.Fatalf("stale reading copy after legacy URL edit: %v", err)
	}
	if _, err = s.db.Exec("UPDATE links SET archive=$1, reader_archive=$2 WHERE id=1", []byte("updated"), []byte("new reading copy")); err != nil {
		t.Fatal(err)
	}
	job.URL = "https://example.test/new"
	if err = s.Update(ctx, 1, job); err != nil {
		t.Fatal(err)
	}
	if _, err = s.ArticleArchive(ctx, 1); err != sql.ErrNoRows {
		t.Fatalf("stale reading copy after URL edit: %v", err)
	}
}

func TestLegacyAPIKeysMigrateAndKeepActivityAcrossRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.db")
	pgtest.Migrate(t, path, `INSERT INTO api_tokens(id,name,hash,created_at) VALUES(7,'Legacy sync','legacy hash','2025-01-02T03:04:05Z');`)
	ctx := context.Background()
	var expected APIKey
	for restart := 0; restart < 3; restart++ {
		s, err := openTestStore(t, path)
		if err != nil {
			t.Fatal(err)
		}
		keys, err := s.APIKeys(ctx)
		if err != nil || len(keys) != 1 {
			s.Close()
			t.Fatalf("keys: %+v (%v)", keys, err)
		}
		if restart == 0 {
			if keys[0].ID != 7 || keys[0].Name != "Legacy sync" || keys[0].CreatedAt != "2025-01-02T03:04:05Z" || !keys[0].Active || keys[0].LastUsedAt != "" {
				t.Fatalf("legacy key changed: %+v", keys[0])
			}
			if !apiKeyAuthenticates(t, s, ctx, "legacy hash") {
				t.Fatal("legacy key rejected")
			}
			active := false
			if err := s.UpdateAPIKey(ctx, 7, nil, &active); err != nil {
				t.Fatal(err)
			}
			keys, err = s.APIKeys(ctx)
			if err != nil || keys[0].LastUsedAt == "" {
				t.Fatalf("activity: %+v (%v)", keys, err)
			}
			expected = keys[0]
		} else if keys[0] != expected || apiKeyAuthenticates(t, s, ctx, "legacy hash") {
			t.Fatalf("disabled key changed after restart: %+v", keys[0])
		}
		if restart == 2 {
			active := true
			if err := s.UpdateAPIKey(ctx, 7, nil, &active); err != nil {
				t.Fatal(err)
			}
			if !apiKeyAuthenticates(t, s, ctx, "legacy hash") {
				t.Fatal("migrated key could not reactivate")
			}
		}
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestLegacyAccountSchemaNeverBecomesClaimable(t *testing.T) {
	for _, fixture := range []string{"", "INSERT INTO account VALUES(1,'disabled','','');", "INSERT INTO api_tokens(id,name,hash,created_at) VALUES(1,'client','disabled','2025-01-01');"} {
		t.Run(fixture, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "legacy.db")
			pgtest.Migrate(t, path, fixture)
			for i := 0; i < 2; i++ {
				s, err := openTestStore(t, path)
				if err != nil {
					t.Fatal(err)
				}
				state, err := s.SetupStatus(context.Background())
				if err != nil || state.SetupRequired || state.PasswordEnabled {
					s.Close()
					t.Fatalf("legacy setup: %+v (%v)", state, err)
				}
				created, err := s.CreateAccount(context.Background(), Account{Username: "intruder", Salt: "salt", Hash: "hash"})
				s.Close()
				if err != nil || created {
					t.Fatalf("legacy claim accepted: %t (%v)", created, err)
				}
			}
		})
	}
}

func TestAccountClaimAcrossIndependentConnections(t *testing.T) {
	path := filepath.Join(t.TempDir(), "shared.db")
	a, err := openTestStore(t, path)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	b, err := openTestStore(t, path)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	var wg sync.WaitGroup
	created := make(chan bool, 2)
	errors := make(chan error, 2)
	start := make(chan struct{})
	for _, s := range []*Store{a, b} {
		wg.Add(1)
		go func(s *Store) {
			defer wg.Done()
			<-start
			ok, err := s.CreateAccount(context.Background(), Account{Username: "owner", Salt: "salt", Hash: "hash"})
			created <- ok
			errors <- err
		}(s)
	}
	close(start)
	wg.Wait()
	close(created)
	close(errors)
	count := 0
	for ok := range created {
		if ok {
			count++
		}
	}
	for err := range errors {
		if err != nil {
			t.Fatal(err)
		}
	}
	if count != 1 {
		t.Fatalf("got %d owners", count)
	}
}

func TestAIProviderUpgradeKeepsLegacySettingsAcrossRestart(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	uri := pgtest.URL(t, dir)
	db, err := sql.Open("pgx", uri)
	if err != nil {
		t.Fatal(err)
	}
	// A schema 6 database that already has a ChatGPT connection, model and consent.
	_, err = db.Exec(initialSchema + challengeSchema + sessionAddressSchema + backupSchema + aiTagSchema + readerArchiveSchema + `
CREATE TABLE pocketmark_migrations(version integer PRIMARY KEY);
INSERT INTO pocketmark_migrations VALUES (1),(2),(3),(4),(5),(6);
INSERT INTO ai_tag_settings(id,enabled,model) VALUES(1,true,'legacy-model');
INSERT INTO ai_tag_credentials(id,envelope) VALUES(1,'\x01020304');`)
	db.Close()
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		s, err := Open(uri, dir)
		if err != nil {
			t.Fatal(err)
		}
		status, err := s.AITagStatus(ctx)
		if err != nil || status.Provider != "chatgpt" || status.Model != "legacy-model" || !status.Enabled {
			t.Fatalf("legacy settings after upgrade: %+v %v", status, err)
		}
		if env, err := s.ReadAITagCredentials(ctx); err != nil || !bytes.Equal(env, []byte{1, 2, 3, 4}) {
			t.Fatalf("ChatGPT session after upgrade: %v %v", env, err)
		}
		s.Close()
	}
}

func TestAITagPromptUpgradeKeepsSettingsAcrossRestart(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	uri := pgtest.URL(t, dir)
	db, err := sql.Open("pgx", uri)
	if err != nil {
		t.Fatal(err)
	}
	// A schema 8 database with Claude selected and tagging enabled.
	_, err = db.Exec(initialSchema + challengeSchema + sessionAddressSchema + backupSchema + aiTagSchema + readerArchiveSchema + aiProviderSchema + captureQueueSchema + `
CREATE TABLE pocketmark_migrations(version integer PRIMARY KEY);
INSERT INTO pocketmark_migrations VALUES (1),(2),(3),(4),(5),(6),(7),(8);
INSERT INTO ai_tag_settings(id,enabled,model,provider) VALUES(1,true,'legacy-model','claude');`)
	if closeErr := db.Close(); closeErr != nil {
		t.Fatal(closeErr)
	}
	if err != nil {
		t.Fatal(err)
	}
	for i := range 2 {
		s, err := Open(uri, dir)
		if err != nil {
			t.Fatal(err)
		}
		status, err := s.AITagStatus(ctx)
		if err != nil || status.Provider != "claude" || status.Model != "legacy-model" || !status.Enabled {
			t.Fatalf("legacy settings after upgrade: %+v %v", status, err)
		}
		want := ""
		if i == 1 {
			want = "Prefer broad topics."
		}
		if status.Prompt != want {
			t.Fatalf("prompt after restart %d: %q", i, status.Prompt)
		}
		if i == 0 {
			if err = s.SetAITagPrompt(ctx, "Prefer broad topics."); err != nil {
				t.Fatal(err)
			}
			if err = s.SetAITagPrompt(ctx, strings.Repeat("x", MaxAITagPrompt+1)); err == nil {
				t.Fatal("over-long prompt accepted")
			}
			// The database enforces the bound for older or foreign writers too.
			if _, err = s.db.ExecContext(ctx, `UPDATE ai_tag_settings SET prompt=repeat('x',4001)`); err == nil {
				t.Fatal("database accepted an over-long prompt")
			}
		}
		if err = s.Close(); err != nil {
			t.Fatal(err)
		}
	}
}
