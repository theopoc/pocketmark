package store

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"pocketmark/internal/capture"
	"pocketmark/internal/pgtest"
)

func insertBulk(t *testing.T, s *Store, url string) int64 {
	t.Helper()
	id, err := insertLink(context.Background(), s.db, Link{URL: url}, insertImport)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

type captureState struct {
	status    string
	priority  int
	retries   int
	delayed   bool
	delaySecs float64
	errorText string
}

func readCaptureState(t *testing.T, s *Store, id int64) captureState {
	t.Helper()
	var c captureState
	if err := s.db.QueryRow(`SELECT status,capture_priority,capture_retries,capture_not_before IS NOT NULL,
coalesce(extract(epoch FROM capture_not_before-now()),0)::float8,error FROM links WHERE id=$1`, id).
		Scan(&c.status, &c.priority, &c.retries, &c.delayed, &c.delaySecs, &c.errorText); err != nil {
		t.Fatal(err)
	}
	return c
}

func makeDue(t *testing.T, s *Store, id int64) {
	t.Helper()
	if _, err := s.db.Exec("UPDATE links SET capture_not_before=now()-interval '1 second' WHERE id=$1", id); err != nil {
		t.Fatal(err)
	}
}

func TestOwnerCapturesComeBeforeBulk(t *testing.T) {
	ctx := context.Background()
	s := testStore(t)
	imported := insertBulk(t, s, "https://imported.example/")
	synced, err := insertLink(ctx, s.db, Link{URL: "https://synced.example/"}, insertSync)
	if err != nil {
		t.Fatal(err)
	}
	owner := createLink(t, s, Link{URL: "https://owner.example/"})
	if p := readCaptureState(t, s, synced).priority; p != capturePriorityBulk {
		t.Fatalf("sync priority %d", p)
	}
	for _, want := range []int64{owner, imported, synced} {
		if got := claim(t, s); got != want {
			t.Fatalf("claimed %d, want %d", got, want)
		}
	}

	// Bulk recapture yields; an individual retry or URL edit is the owner's.
	for _, id := range []int64{owner, imported} {
		if _, err := s.db.Exec("UPDATE links SET status='ready' WHERE id=$1", id); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Bulk(ctx, BulkChange{IDs: []int64{owner}, Action: "capture"}); err != nil {
		t.Fatal(err)
	}
	if err := s.Queue(ctx, imported); err != nil {
		t.Fatal(err)
	}
	if p := readCaptureState(t, s, owner).priority; p != capturePriorityBulk {
		t.Fatalf("bulk recapture priority %d", p)
	}
	if got := claim(t, s); got != imported {
		t.Fatalf("individual retry not first: %d", got)
	}
	edited := getLink(t, s, synced)
	if _, err := s.db.Exec("UPDATE links SET status='ready' WHERE id=$1", synced); err != nil {
		t.Fatal(err)
	}
	edited.URL = "https://synced.example/moved"
	if err := s.Update(ctx, synced, edited); err != nil {
		t.Fatal(err)
	}
	if c := readCaptureState(t, s, synced); c.status != "pending" || c.priority != capturePriorityOwner {
		t.Fatalf("edited URL: %+v", c)
	}
}

func TestTransientCaptureFailuresRetryWithBackoff(t *testing.T) {
	ctx := context.Background()
	s := testStore(t)
	id := createLink(t, s, Link{URL: "https://flaky.example/"})
	busy := &capture.HTTPStatusError{StatusCode: 503}
	for attempt, delay := range captureRetryDelays {
		l, err := s.Next(ctx)
		if err != nil || l.ID != id || int(l.captureRetries) != attempt {
			t.Fatalf("attempt %d: %+v %v", attempt, l, err)
		}
		if err = s.Finish(ctx, l, capture.Result{}, busy); err != nil {
			t.Fatal(err)
		}
		c := readCaptureState(t, s, id)
		if c.status != "pending" || c.retries != attempt+1 || !c.delayed || c.errorText != busy.Error() {
			t.Fatalf("after attempt %d: %+v", attempt, c)
		}
		if c.delaySecs < delay.Seconds()-30 || c.delaySecs > delay.Seconds()+1 {
			t.Fatalf("attempt %d delay %.0fs, want %s", attempt, c.delaySecs, delay)
		}
		if _, err = s.Next(ctx); !errors.Is(err, sql.ErrNoRows) {
			t.Fatalf("delayed retry claimed early: %v", err)
		}
		if q := queueStats(t, s)["capture"]; q.Pending != 1 || q.OldestAgeSeconds != 0 {
			t.Fatalf("delayed retry stats: %+v", q)
		}
		makeDue(t, s, id)
	}
	l, err := s.Next(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Finish(ctx, l, capture.Result{}, busy); err != nil {
		t.Fatal(err)
	}
	if c := readCaptureState(t, s, id); c.status != "failed" || c.retries != len(captureRetryDelays) {
		t.Fatalf("exhausted retries: %+v", c)
	}

	// A manual retry starts over, at once.
	if err = s.Queue(ctx, id); err != nil {
		t.Fatal(err)
	}
	if c := readCaptureState(t, s, id); c.status != "pending" || c.retries != 0 || c.delayed {
		t.Fatalf("manual retry: %+v", c)
	}
}

// The library polls on Stats.CaptureWait: it must not report progress as
// imminent while every unfinished capture waits on a delayed retry.
func TestStatsCaptureWaitFollowsNextDueCapture(t *testing.T) {
	ctx := context.Background()
	s := testStore(t)
	wait := func() Stats {
		t.Helper()
		stats, err := s.Stats(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return stats
	}
	if got := wait(); got.Pending != 0 || got.CaptureWait != 0 {
		t.Fatalf("empty library: %+v", got)
	}
	createLink(t, s, Link{URL: "https://flaky.example/"})
	if got := wait(); got.Pending != 1 || got.CaptureWait != 0 {
		t.Fatalf("queued capture: %+v", got)
	}
	l, err := s.Next(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got := wait(); got.Pending != 1 || got.CaptureWait != 0 {
		t.Fatalf("running capture: %+v", got)
	}
	if err = s.Finish(ctx, l, capture.Result{}, &capture.HTTPStatusError{StatusCode: 503}); err != nil {
		t.Fatal(err)
	}
	delay := int(captureRetryDelays[0].Seconds())
	if got := wait(); got.Pending != 1 || got.CaptureWait < delay-30 || got.CaptureWait > delay {
		t.Fatalf("delayed retry: %+v, want about %ds", got, delay)
	}
	// Another capture that can run now makes progress imminent again.
	createLink(t, s, Link{URL: "https://other.example/"})
	if got := wait(); got.Pending != 2 || got.CaptureWait != 0 {
		t.Fatalf("delayed and due captures: %+v", got)
	}
}

func TestPermanentCaptureFailureIsNotRetried(t *testing.T) {
	ctx := context.Background()
	s := testStore(t)
	id := createLink(t, s, Link{URL: "https://gone.example/"})
	l, err := s.Next(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Finish(ctx, l, capture.Result{}, &capture.HTTPStatusError{StatusCode: 404}); err != nil {
		t.Fatal(err)
	}
	if c := readCaptureState(t, s, id); c.status != "failed" || c.retries != 0 || c.delayed {
		t.Fatalf("permanent failure: %+v", c)
	}
}

func TestRequestsCancelPendingRetryDelay(t *testing.T) {
	ctx := context.Background()
	s := testStore(t)
	id := createLink(t, s, Link{URL: "https://flaky.example/a"})
	delayed := func() {
		t.Helper()
		l, err := s.Next(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if err = s.Finish(ctx, l, capture.Result{}, context.DeadlineExceeded); err != nil {
			t.Fatal(err)
		}
		if c := readCaptureState(t, s, id); !c.delayed || c.retries != 1 {
			t.Fatalf("not delayed: %+v", c)
		}
	}

	delayed()
	if err := s.Queue(ctx, id); err != nil {
		t.Fatal(err)
	}
	if got := claim(t, s); got != id {
		t.Fatalf("manual retry did not run now: %d", got)
	}
	if err := s.Finish(ctx, getLinkForCapture(t, s, id), capture.Result{}, context.DeadlineExceeded); err != nil {
		t.Fatal(err)
	}

	// A URL change is a new capture: delay and count reset by trigger.
	edited := getLink(t, s, id)
	edited.URL = "https://flaky.example/b"
	if err := s.Update(ctx, id, edited); err != nil {
		t.Fatal(err)
	}
	if c := readCaptureState(t, s, id); c.status != "pending" || c.retries != 0 || c.delayed {
		t.Fatalf("URL change kept retry state: %+v", c)
	}
}

func TestCaptureSchedulingUpgradeLetsNewSavesPassBacklog(t *testing.T) {
	dir := t.TempDir()
	uri := pgtest.URL(t, dir)
	db, err := sql.Open("pgx", uri)
	if err != nil {
		t.Fatal(err)
	}
	// A schema 10 database (an earlier build of this change) with a queued
	// backlog link and a finished one.
	_, err = db.Exec(initialSchema + challengeSchema + sessionAddressSchema + backupSchema + aiTagSchema + readerArchiveSchema + aiProviderSchema + captureQueueSchema + aiTagPromptSchema + captureHostSchema + `
CREATE TABLE pocketmark_migrations(version integer PRIMARY KEY);
INSERT INTO pocketmark_migrations VALUES (1),(2),(3),(4),(5),(6),(7),(8),(9),(10);
INSERT INTO links(url,title,created_at,updated_at) VALUES('https://backlog.example/','backlog','2026-01-01T00:00:00Z','2026-01-01T00:00:00Z');
INSERT INTO links(url,title,status,created_at,updated_at) VALUES('https://done.example/','done','ready','2026-01-01T00:00:00Z','2026-01-01T00:00:00Z');`)
	if closeErr := db.Close(); closeErr != nil {
		t.Fatal(closeErr)
	}
	if err != nil {
		t.Fatal(err)
	}
	var backlog, done, fresh int64
	for i := range 2 {
		s, err := Open(uri, dir)
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			if err = s.db.QueryRow("SELECT id FROM links WHERE url='https://backlog.example/'").Scan(&backlog); err != nil {
				t.Fatal(err)
			}
			if err = s.db.QueryRow("SELECT id FROM links WHERE url='https://done.example/'").Scan(&done); err != nil {
				t.Fatal(err)
			}
			fresh = createLink(t, s, Link{URL: "https://fresh.example/"})
		}
		if c := readCaptureState(t, s, backlog); c.priority != capturePriorityBulk || c.retries != 0 || c.delayed {
			t.Fatalf("restart %d: backlog %+v", i, c)
		}
		if c := readCaptureState(t, s, done); c.priority != capturePriorityOwner {
			t.Fatalf("restart %d: finished link %+v", i, c)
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
	for _, want := range []int64{fresh, backlog} {
		if got := claim(t, s); got != want {
			t.Fatalf("claimed %d, want %d", got, want)
		}
	}
}

// getLinkForCapture rebuilds the reservation Finish needs for a running capture.
func getLinkForCapture(t *testing.T, s *Store, id int64) Link {
	t.Helper()
	l := getLink(t, s, id)
	if err := s.db.QueryRow("SELECT capture_attempt,capture_retries FROM links WHERE id=$1", id).Scan(&l.captureAttempt, &l.captureRetries); err != nil {
		t.Fatal(err)
	}
	return l
}
