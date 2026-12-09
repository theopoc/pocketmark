package store

import (
	"context"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"pocketmark/internal/capture"
	"pocketmark/internal/fault"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
)

// Store owns the PostgreSQL connection pool, complete schema and disk-backed work files.
// A successful Open is sufficient for every operation; HTTP construction never
// initializes or migrates persistence.
type Store struct {
	db          *sql.DB
	directory   string
	databaseURL string
	claimMu     sync.Mutex
}
type Link struct {
	metadata         metadataSource
	captureAttempt   int64
	captureRetries   int16
	HasThumbnail     bool     `json:"hasThumbnail,omitempty"`
	ID               int64    `json:"id"`
	Type             string   `json:"type"`
	URL              string   `json:"url"`
	Title            string   `json:"title"`
	Description      string   `json:"description"`
	Notes            string   `json:"notes"`
	CollectionID     *int64   `json:"collectionId"`
	Tags             []string `json:"tags"`
	Favorite         bool     `json:"favorite"`
	Read             bool     `json:"read"`
	Status           string   `json:"status"`
	Error            string   `json:"error,omitempty"`
	Content          string   `json:"content,omitempty"`
	SearchSnippet    string   `json:"searchSnippet,omitempty"`
	ArchiveAvailable bool     `json:"archiveAvailable"`
	CreatedAt        string   `json:"createdAt"`
	UpdatedAt        string   `json:"updatedAt"`
}
type Collection struct {
	ID          int64   `json:"id"`
	Name        string  `json:"name"`
	ParentID    *int64  `json:"parentId"`
	Description *string `json:"description,omitempty"`
}
type Filter struct {
	Query, Collection, Sort string
	Tags                    []string
	Fuzzy                   bool
	Favorite, Unread        bool
	// Status keeps only links in one capture state; empty selects every state.
	Status string
	Page   int
	// PageSize is the number of links per page; zero selects DefaultPageSize.
	PageSize int
}

// CaptureStatuses lists the capture states a link can be in.
var CaptureStatuses = []string{"pending", "processing", "ready", "failed"}

// DefaultPageSize and MaxPageSize bound bookmark list pages.
const (
	DefaultPageSize = 40
	MaxPageSize     = 200
)

type Page struct {
	Links    []Link `json:"links"`
	Total    int    `json:"total"`
	Page     int    `json:"page"`
	PageSize int    `json:"pageSize"`
}

func Open(databaseURL, directory string) (*Store, error) {
	if databaseURL == "" {
		return nil, fault.New("configuration", "database_url_missing", "POCKETMARK_DATABASE_URL is required")
	}
	u, err := url.Parse(databaseURL)
	if err != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") {
		return nil, fault.New("configuration", "database_url_invalid", "POCKETMARK_DATABASE_URL must be a postgres:// or postgresql:// URI")
	}
	cfg, err := pgx.ParseConfig(databaseURL)
	if err != nil {
		return nil, fault.New("configuration", "database_url_invalid", "POCKETMARK_DATABASE_URL could not be parsed as PostgreSQL connection settings")
	}
	directory, err = filepath.Abs(directory)
	if err != nil {
		return nil, err
	}
	if err = os.MkdirAll(directory, 0700); err != nil {
		return nil, err
	}
	db := stdlib.OpenDB(*cfg)
	db.SetMaxOpenConns(4)
	db.SetMaxIdleConns(2)
	s := &Store{db: db, directory: directory, databaseURL: databaseURL}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if err = s.initializeSchema(ctx); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}
func (s *Store) Close() error { return s.db.Close() }

// IsFileURL recognizes opaque identifiers of local library documents. They are
// never passed to the network capture worker or exported as browser bookmarks.
func IsFileURL(raw string) bool {
	const prefix = "pocketmark-file:"
	if !strings.HasPrefix(raw, prefix) || len(raw) != len(prefix)+64 {
		return false
	}
	token := strings.TrimPrefix(raw, prefix)
	_, e := hex.DecodeString(token)
	return e == nil && token == strings.ToLower(token)
}

// Normalize applies bounded field sizes before records enter the database.
func Normalize(l *Link) error {
	l.URL = strings.TrimSpace(l.URL)
	u, err := url.Parse(l.URL)
	if !IsFileURL(l.URL) && (err != nil || u.Hostname() == "" || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil || len(l.URL) > 4096) {
		return fault.Invalid("URL must be an http(s) address without credentials (maximum 4096 bytes)")
	}
	// A URL used as the automatic title is bounded by the URL limit above.
	// Accept it on edits/import too, so long URLs can round-trip losslessly.
	if (len(l.Title) > 1024 && l.Title != l.URL) || len(l.Description) > 8192 || len(l.Notes) > 65536 || len(l.Tags) > 32 {
		return fault.Invalid("field limit exceeded: title 1 KiB, description 8 KiB, notes 64 KiB, 32 tags")
	}
	l.Type = "url"
	if IsFileURL(l.URL) {
		l.Type = "file"
	}
	l.Title = strings.TrimSpace(l.Title)
	if l.Title == "" {
		l.Title = l.URL
	}
	tags := []string{}
	seen := map[string]bool{}
	for _, t := range l.Tags {
		raw := strings.TrimSpace(t)
		t = strings.ToLower(raw)
		if len(raw) > 80 {
			// These two Unicode simple lowercase mappings grow by one UTF-8
			// byte. Their canonical form must round-trip after migration.
			originalBytes := len(t) - strings.Count(t, "ⱥ") - strings.Count(t, "ⱦ")
			if raw != t || originalBytes > 80 {
				return fault.Invalid("tag exceeds 80 bytes")
			}
		}
		if t != "" && !seen[t] {
			seen[t] = true
			tags = append(tags, t)
		}
	}
	l.Tags = tags
	if l.CollectionID != nil && *l.CollectionID <= 0 {
		l.CollectionID = nil
	}
	return nil
}

type executor interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

// Insert adds a link saved by the owner; its capture is claimed before bulk work.
func Insert(ctx context.Context, ex executor, l Link) (int64, error) {
	return insertLink(ctx, ex, l, insertOwner)
}

// insertMode says who adds a link: the owner, an import (which skips existing
// URLs), or a bookmark sync. Imports and sync capture at bulk priority.
type insertMode int

const (
	insertOwner insertMode = iota
	insertImport
	insertSync
)

func insertLink(ctx context.Context, ex executor, l Link, mode insertMode) (int64, error) {
	if err := Normalize(&l); err != nil {
		return 0, err
	}
	tags, _ := json.Marshal(l.Tags)
	now := time.Now().UTC().Format(time.RFC3339Nano)
	status := "pending"
	if IsFileURL(l.URL) {
		status = "ready"
	}
	priority := capturePriorityOwner
	if mode != insertOwner {
		priority = capturePriorityBulk
	}
	query := `INSERT INTO links(url,title,description,notes,collection_id,tags,favorite,read,created_at,updated_at,status,ai_private_title,ai_private_description,capture_priority) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)`
	if mode == insertImport {
		query += " ON CONFLICT (url_digest(url)) DO NOTHING"
	}
	var id int64
	private := l.metadata.insertPrivacy()
	err := ex.QueryRowContext(ctx, query+" RETURNING id", l.URL, l.Title, l.Description, l.Notes, l.CollectionID, string(tags), l.Favorite, l.Read, now, now, status, private.title, private.description, priority).Scan(&id)
	return id, err
}
func (s *Store) Create(ctx context.Context, l Link) (int64, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	l.metadata = sourceOwner
	id, err := Insert(ctx, tx, l)
	if err != nil {
		return 0, err
	}
	// Imports, XBEL and standalone file creation use Insert directly.
	_, err = tx.ExecContext(ctx, `INSERT INTO ai_tag_jobs(link_id,url_hash)
SELECT l.id,url_digest(l.url) FROM links l,ai_tag_settings s WHERE l.id=$1 AND s.enabled
AND l.tags='[]' AND l.url NOT LIKE 'pocketmark-file:%'`, id)
	if err != nil {
		return 0, err
	}
	return id, tx.Commit()
}
func (s *Store) Update(ctx context.Context, id int64, l Link) error {
	var oldURL string
	if e := s.db.QueryRowContext(ctx, "SELECT url FROM links WHERE id=$1", id).Scan(&oldURL); e != nil {
		return e
	}
	if (IsFileURL(oldURL) || IsFileURL(l.URL)) && oldURL != l.URL {
		return fault.Invalid("a file document identifier cannot be changed")
	}

	if err := Normalize(&l); err != nil {
		return err
	}
	tags, _ := json.Marshal(l.Tags)
	var args sqlArgs
	set := metadataWrite{source: sourceOwner, title: l.Title, description: l.Description}.assignments(&args)
	u := args.add(l.URL)
	r, err := s.db.ExecContext(ctx, `UPDATE links SET `+set+`,notes=`+args.add(l.Notes)+`,collection_id=`+args.add(l.CollectionID)+`,tags=`+args.add(string(tags))+
		`,favorite=`+args.add(l.Favorite)+`,read=`+args.add(l.Read)+`,updated_at=`+args.add(time.Now().UTC().Format(time.RFC3339Nano))+`,
 status=CASE WHEN url<>`+u+` THEN 'pending' ELSE status END,error=CASE WHEN url<>`+u+` THEN '' ELSE error END,
 capture_priority=CASE WHEN url<>`+u+` THEN `+strconv.Itoa(capturePriorityOwner)+` ELSE capture_priority END,
 content=CASE WHEN url<>`+u+` THEN '' ELSE content END,archive=CASE WHEN url<>`+u+` THEN NULL ELSE archive END,
 reader_archive=CASE WHEN url<>`+u+` THEN NULL ELSE reader_archive END,url=`+u+` WHERE id=`+args.add(id), args...)
	return affected(r, err)
}
func affected(r sql.Result, err error) error {
	if err != nil {
		return err
	}
	n, err := r.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return sql.ErrNoRows
	}
	return nil
}
func (s *Store) Delete(ctx context.Context, id int64) error {
	r, e := s.db.ExecContext(ctx, "DELETE FROM links WHERE id=$1", id)
	return affected(r, e)
}

const columns = `l.id,l.url,l.title,l.description,l.notes,l.collection_id,l.tags,l.favorite,l.read,l.status,l.error,l.archive IS NOT NULL,l.created_at,l.updated_at`

type scanner interface{ Scan(...any) error }

func scan(row scanner, withContent bool, extra ...any) (Link, error) {
	var l Link
	var tags string
	dst := []any{&l.ID, &l.URL, &l.Title, &l.Description, &l.Notes, &l.CollectionID, &tags, &l.Favorite, &l.Read, &l.Status, &l.Error, &l.ArchiveAvailable, &l.CreatedAt, &l.UpdatedAt}
	if withContent {
		dst = append(dst, &l.Content)
	}
	dst = append(dst, extra...)
	err := row.Scan(dst...)
	if err == nil {
		err = json.Unmarshal([]byte(tags), &l.Tags)
	}
	l.Type = "url"
	if IsFileURL(l.URL) {
		l.Type = "file"
	}
	return l, err
}
func (s *Store) Get(ctx context.Context, id int64) (Link, error) {
	return scan(s.db.QueryRowContext(ctx, "SELECT "+columns+",l.content FROM links l WHERE id=$1", id), true)
}
func (s *Store) List(ctx context.Context, f Filter) (Page, error) {
	if f.Page < 1 {
		f.Page = 1
	}
	if f.PageSize == 0 {
		f.PageSize = DefaultPageSize
	}
	if f.PageSize < 1 || f.PageSize > MaxPageSize {
		return Page{Links: []Link{}, Page: f.Page, PageSize: DefaultPageSize}, fault.Invalid("page size must be between 1 and 200")
	}
	p := Page{Links: []Link{}, Page: f.Page, PageSize: f.PageSize}
	where := " WHERE 1=1"
	args := []any{}
	bind := func(value any) string {
		args = append(args, value)
		return "$" + strconv.Itoa(len(args))
	}
	snippet := ",''"
	if len(f.Query) > 512 {
		return p, fault.Invalid("query exceeds 512 bytes")
	}
	terms := strings.FieldsFunc(f.Query, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	if len(terms) > 0 {
		termsArg := bind(terms)
		q := "to_tsquery('pocketmark_search',lower(unaccent(array_to_string(" + termsArg + "::text[],':* & ')) COLLATE pg_unicode_fast) || ':*')"
		exact := "l.search_vector @@ " + q
		where += " AND (" + exact
		if f.Fuzzy {
			where += " OR near_metadata(" + termsArg + ",concat_ws(' ',l.title,l.url,l.description,l.notes,l.tags))"
		}
		where += ")"
		snippet = ",CASE WHEN " + exact + " THEN search_excerpt(ARRAY[l.title,l.url,l.description,l.notes,l.tags,l.content]," + termsArg + ") ELSE '' END"

	} else if strings.TrimSpace(f.Query) != "" {
		where += " AND false"
	}
	if f.Collection == "0" {
		where += " AND l.collection_id IS NULL"
	} else if f.Collection != "" {
		where += " AND l.collection_id=" + bind(f.Collection)
	}
	if len(f.Tags) > 0 {
		tags := make([]string, len(f.Tags))
		for i, name := range f.Tags {
			tags[i] = strings.ToLower(strings.TrimSpace(name))
		}
		where += " AND l.tags::jsonb ?& array_remove(" + bind(tags) + "::text[],'')"
	}
	if f.Favorite {
		where += " AND l.favorite"
	}
	if f.Unread {
		where += " AND NOT l.read"
	}
	if f.Status != "" {
		if !slices.Contains(CaptureStatuses, f.Status) {
			return p, fault.Invalid("status must be pending, processing, ready or failed")
		}
		where += " AND l.status=" + bind(f.Status)
	}
	if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM links l"+where, args...).Scan(&p.Total); err != nil {
		return p, err
	}
	limit := bind(p.PageSize)
	offset := bind((f.Page - 1) * p.PageSize)
	order := map[string]string{"": "l.id DESC", "newest": "link_instant(l.created_at) DESC,l.id DESC", "oldest": "link_instant(l.created_at),l.id", "title": "lower(l.title),l.id", "title_desc": "lower(l.title) DESC,l.id", "updated": "link_instant(l.updated_at) DESC,l.id DESC"}[f.Sort]
	if order == "" {
		return p, fault.Invalid("invalid sort")
	}
	rows, err := s.db.QueryContext(ctx, "SELECT "+columns+snippet+",EXISTS(SELECT 1 FROM thumbnails t WHERE t.link_id=l.id) FROM links l"+where+" ORDER BY "+order+" LIMIT "+limit+" OFFSET "+offset, args...)
	if err != nil {
		return p, err
	}
	defer rows.Close()
	for rows.Next() {
		var excerpt string
		var hasThumbnail bool
		l, err := scan(rows, false, &excerpt, &hasThumbnail)
		l.HasThumbnail = hasThumbnail
		if err != nil {
			return p, err
		}
		l.SearchSnippet = excerpt
		p.Links = append(p.Links, l)
	}
	return p, rows.Err()
}
func (s *Store) Collections(ctx context.Context) ([]Collection, error) {
	rows, e := s.db.QueryContext(ctx, "SELECT id,name,parent_id,description FROM collections ORDER BY lower(name),id")
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []Collection{}
	for rows.Next() {
		var c Collection
		if e := rows.Scan(&c.ID, &c.Name, &c.ParentID, &c.Description); e != nil {
			return nil, e
		}
		out = append(out, c)
	}
	return out, rows.Err()
}
func (s *Store) AddCollection(ctx context.Context, c Collection) (int64, error) {
	c.Name = strings.TrimSpace(c.Name)
	if c.Name == "" || len(c.Name) > 120 {
		return 0, fault.Invalid("collection name must be 1–120 bytes")
	}
	if c.Description != nil && len(*c.Description) > 8192 {
		return 0, fault.Invalid("collection description exceeds 8 KiB")
	}
	var id int64
	e := s.db.QueryRowContext(ctx, "INSERT INTO collections(name,parent_id,description) VALUES($1,$2,COALESCE($3,'')) RETURNING id", c.Name, c.ParentID, c.Description).Scan(&id)
	return id, e
}
func (s *Store) DeleteCollection(ctx context.Context, id int64) error {
	r, e := s.db.ExecContext(ctx, "DELETE FROM collections WHERE id=$1", id)
	return affected(r, e)
}

// Queue requests a capture for the owner: it is claimed before bulk work and
// runs now, even if an automatic retry was waiting.
func (s *Store) Queue(ctx context.Context, id int64) error {
	r, e := s.db.ExecContext(ctx, "UPDATE links SET status='pending',error='',"+requeueCapture+" WHERE id=$1 AND status<>'processing' AND url NOT LIKE 'pocketmark-file:%'", id, capturePriorityOwner)
	return affected(r, e)
}

// Capture priorities: the owner's saves and retries come before imports, sync
// and bulk recapture (migration 010).
const (
	capturePriorityOwner = 0
	capturePriorityBulk  = 1
)

// requeueCapture is the SET fragment of an explicit capture request; $2 is the
// priority. It cancels a pending automatic retry delay.
const requeueCapture = "capture_priority=$2,capture_retries=0,capture_not_before=NULL"

// captureRetryDelays spaces automatic retries of transient capture failures;
// its length is the number of retries before a capture is marked failed.
var captureRetryDelays = []time.Duration{time.Minute, 5 * time.Minute, 30 * time.Minute, 2 * time.Hour}

// captureClaimLock serializes capture reservations across processes, so two
// workers cannot both see a host as idle and claim it at the same time.
const captureClaimLock = 1678904022

// Next reserves the oldest due capture of the highest priority whose host has no
// running capture, so concurrent workers spread over sites instead of bursting
// requests at one. It returns sql.ErrNoRows when nothing is claimable.
func (s *Store) Next(ctx context.Context) (Link, error) {
	// One waiter per process: other workers queue here, not on pooled connections.
	s.claimMu.Lock()
	defer s.claimMu.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Link{}, err
	}
	// After Commit, Rollback is a no-op; before it, the claim is discarded.
	defer func() { _ = tx.Rollback() }()
	if _, err = tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock($1)", captureClaimLock); err != nil {
		return Link{}, err
	}
	// Expired reservations can be reclaimed after a worker disappears and do not
	// keep their host busy. Incrementing the attempt fences an earlier worker that
	// finishes late. statement_timestamp(), unlike now(), starts after the lock
	// wait, so waiting neither shortens the lease nor ages the expiry checks.
	var l Link
	var tags string
	err = tx.QueryRowContext(ctx, `UPDATE links SET status='processing', capture_until=statement_timestamp()+interval '2 minutes',capture_attempt=capture_attempt+1
WHERE id=(SELECT id FROM links c WHERE (status='pending' OR (status='processing' AND capture_until <= statement_timestamp()))
AND url NOT LIKE 'pocketmark-file:%'
AND (capture_not_before IS NULL OR capture_not_before <= statement_timestamp())
AND capture_host(url) <> ALL(ARRAY(SELECT capture_host(url) FROM links WHERE status='processing' AND capture_until > statement_timestamp()))
ORDER BY capture_priority, id FOR UPDATE SKIP LOCKED LIMIT 1)
RETURNING id,url,title,description,notes,collection_id,tags,favorite,read,status,error,archive IS NOT NULL,created_at,updated_at,capture_attempt,capture_retries`).
		Scan(&l.ID, &l.URL, &l.Title, &l.Description, &l.Notes, &l.CollectionID, &tags, &l.Favorite, &l.Read, &l.Status, &l.Error, &l.ArchiveAvailable, &l.CreatedAt, &l.UpdatedAt, &l.captureAttempt, &l.captureRetries)
	if err != nil {
		return Link{}, err
	}
	l.Type = "url"
	if err = json.Unmarshal([]byte(tags), &l.Tags); err != nil {
		return Link{}, err
	}
	return l, tx.Commit()
}
func (s *Store) Finish(ctx context.Context, l Link, captured capture.Result, fetchErr error) error {
	if fetchErr != nil {
		if capture.Transient(fetchErr) && int(l.captureRetries) < len(captureRetryDelays) {
			// Requeue with a delay; incrementing capture_retries tells the
			// reset_capture_retry trigger this is not a new request.
			delay := captureRetryDelays[l.captureRetries].Seconds()
			_, e := s.db.ExecContext(ctx, `UPDATE links SET status='pending',error=$1,capture_retries=capture_retries+1,
capture_not_before=statement_timestamp()+make_interval(secs => $5) WHERE id=$2 AND url=$3 AND status='processing' AND capture_attempt=$4`,
				fetchErr.Error(), l.ID, l.URL, l.captureAttempt, delay)
			return e
		}
		_, e := s.db.ExecContext(ctx, "UPDATE links SET status='failed',error=$1 WHERE id=$2 AND url=$3 AND status='processing' AND capture_attempt=$4", fetchErr.Error(), l.ID, l.URL, l.captureAttempt)
		return e
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	var args sqlArgs
	content := args.add(captured.Content)
	set := metadataWrite{source: sourceCapture, title: captured.Title, description: captured.Description, excerpt: content}.assignments(&args)
	result, e := tx.ExecContext(ctx, `UPDATE links SET status='ready',error='',`+set+`,
content=`+content+`,archive=`+args.add(captured.HTML)+`,reader_archive=NULL WHERE id=`+args.add(l.ID)+` AND url=`+args.add(l.URL)+
		` AND status='processing' AND capture_attempt=`+args.add(l.captureAttempt), args...)
	if e != nil {
		return e
	}
	changed, e := result.RowsAffected()
	if e != nil {
		return e
	}
	if changed > 0 {
		// The original and its derivative commit together. Install the derivative
		// after invalidation, even if it is byte-identical to the previous one.
		if len(captured.ReaderHTML) > 0 {
			if _, e = tx.ExecContext(ctx, "UPDATE links SET reader_archive=$1 WHERE id=$2", captured.ReaderHTML, l.ID); e != nil {
				return e
			}
		}
		if len(captured.Thumbnail) > 512<<10 {
			return errors.New("thumbnail exceeds 512 KiB")
		}
		if _, e = tx.ExecContext(ctx, "DELETE FROM thumbnails WHERE link_id=$1", l.ID); e != nil {
			return e
		}
		if len(captured.Thumbnail) > 0 {
			if _, e = tx.ExecContext(ctx, "INSERT INTO thumbnails(link_id,data) VALUES($1,$2)", l.ID, captured.Thumbnail); e != nil {
				return e
			}
		}
	}
	return tx.Commit()
}
