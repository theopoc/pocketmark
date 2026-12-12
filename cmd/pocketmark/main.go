package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"pocketmark/internal/backup"
	"pocketmark/internal/capture"
	"pocketmark/internal/fault"
	"pocketmark/internal/observability"
	"pocketmark/internal/server"
	"pocketmark/internal/store"
)

func loadServerSecret(dir string, allowGenerate bool) (string, error) {
	token := strings.TrimSpace(os.Getenv("POCKETMARK_SERVER_SECRET"))
	if token == "" {
		token = strings.TrimSpace(os.Getenv("POCKETMARK_TOKEN"))
	}
	if token == "" {
		path := filepath.Join(dir, "server-secret")
		raw, e := os.ReadFile(path)
		if errors.Is(e, os.ErrNotExist) {
			// Existing installations need the original key to decrypt their TOTP
			// secret and retain session digests. It is no longer an API credential.
			legacy, legacyErr := os.ReadFile(filepath.Join(dir, "access-token"))
			if legacyErr == nil {
				token = strings.TrimSpace(string(legacy))
			} else if !errors.Is(legacyErr, os.ErrNotExist) {
				return "", legacyErr
			} else {
				if !allowGenerate {
					return "", fault.New("configuration", "server_secret_missing", "server secret missing for existing library; restore it or use -reset-mfa")
				}
				buf := make([]byte, 32)
				if _, e = rand.Read(buf); e != nil {
					return "", e
				}
				token = hex.EncodeToString(buf)
				f, e := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
				if e != nil {
					return "", e
				}
				_, e = f.WriteString(token + "\n")
				closeErr := f.Close()
				if e != nil {
					return "", e
				}
				if closeErr != nil {
					return "", closeErr
				}
			}
		} else if e != nil {
			return "", e
		} else {
			token = strings.TrimSpace(string(raw))
		}
	}
	if len(token) < 24 {
		return "", fault.New("configuration", "server_secret_too_short", "server secret must contain at least 24 characters")
	}
	return token, nil
}

func resetAccountFromInput(s *store.Store, input io.Reader) error {
	var credentials struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	data, err := io.ReadAll(io.LimitReader(input, 4097))
	if err != nil || len(data) > 4096 {
		return fault.New("configuration", "recovery_input_limit", "account JSON exceeds 4096 bytes or cannot be read")
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&credentials); err != nil {
		return fault.New("configuration", "recovery_input_invalid", "invalid account JSON")
	}
	var extra any
	if decoder.Decode(&extra) != io.EOF {
		return fault.New("configuration", "recovery_input_multiple", "expected a single account JSON document")
	}
	return server.ResetLocalAccount(context.Background(), s, credentials.Username, credentials.Password)
}

func main() {
	if err := observability.ConfigureLogging(os.Stdout, os.Getenv("POCKETMARK_LOG_LEVEL")); err != nil {
		_ = observability.ConfigureLogging(os.Stdout, "INFO") // "INFO" is always valid
		observability.Fatal(context.Background(), "logging_configuration_failed", err)
		os.Exit(1)
	}
	if e := run(); e != nil {
		// The process cannot continue: FATAL, then exit.
		observability.Fatal(context.Background(), "process_failed", e)
		os.Exit(1)
	}
}
func run() (runErr error) {
	operation := "process.configure"
	defer func() { runErr = fault.Wrap(operation, runErr) }()
	addr := flag.String("listen", env("POCKETMARK_LISTEN", "127.0.0.1:8090"), "HTTP listen address")
	data := flag.String("data", env("POCKETMARK_DATA", "./data"), "data directory")
	noCapture := flag.Bool("no-capture", os.Getenv("POCKETMARK_CAPTURE") == "false", "disable background page capture")
	resetMFA := flag.Bool("reset-mfa", false, "reset MFA locally while the server is stopped")
	resetAccount := flag.Bool("reset-account", false, "read account credentials as JSON from stdin while the server is stopped")
	encrypted := flag.String("decrypt-backup", "", "decrypt a remote backup offline using the original server secret")
	output := flag.String("output", "", "new ZIP path for -decrypt-backup")
	flag.Parse()
	if *encrypted != "" || *output != "" {
		if *resetMFA || *resetAccount {
			return fault.New("configuration", "recovery_flags_conflict", "choose only one recovery command")
		}
		return decryptBackup(*data, *encrypted, *output)
	}
	if *resetMFA && *resetAccount {
		return fault.New("configuration", "recovery_flags_conflict", "choose only one recovery command")
	}
	operation = "config.rate_limit"
	rate, err := strconv.Atoi(env("POCKETMARK_RATE_LIMIT", "10"))
	if err != nil {
		return fault.New("configuration", "invalid_rate_limit", "POCKETMARK_RATE_LIMIT must be an integer")
	}
	operation = "config.rate_burst"
	burst, err := strconv.Atoi(env("POCKETMARK_RATE_BURST", "100"))
	if err != nil {
		return fault.New("configuration", "invalid_rate_burst", "POCKETMARK_RATE_BURST must be an integer")
	}
	operation = "config.capture_workers"
	workers, err := captureWorkers(os.Getenv("POCKETMARK_CAPTURE_WORKERS"))
	if err != nil {
		return err
	}
	operation = "config.tracing"
	traceConfig, err := observability.TraceConfigFromEnv()
	if err != nil {
		return err
	}
	// A soft Go heap budget, not an RSS cap; PostgreSQL memory is separate.
	if os.Getenv("GOMEMLIMIT") == "" {
		debug.SetMemoryLimit(32 * 1024 * 1024)
	}
	debug.SetGCPercent(50)
	operation = "storage.directory"
	dir, e := filepath.Abs(*data)
	if e != nil {
		return e
	}
	if e = os.MkdirAll(dir, 0700); e != nil {
		return e
	}
	if _, err := os.Stat(filepath.Join(dir, "pocketmark.db")); err == nil {
		return fault.New("configuration", "legacy_storage", "SQLite library detected: migrate it before starting Pocketmark (docs/MIGRATION_POSTGRESQL.md)")
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	operation = "config.origin"
	origin := os.Getenv("POCKETMARK_ORIGIN")
	if e = server.ValidateOrigin(origin); e != nil {
		return e
	}
	operation = "database.open"
	s, e := store.Open(os.Getenv("POCKETMARK_DATABASE_URL"), dir)
	if e != nil {
		return e
	}
	defer s.Close()
	operation = "config.server_secret"
	setup, e := s.SetupStatus(context.Background())
	if e != nil {
		return e
	}
	token, e := loadServerSecret(dir, setup.SetupRequired || *resetMFA)
	if e != nil {
		return e
	}
	if *resetAccount {
		operation = "recovery.account"
		if err := resetAccountFromInput(s, os.Stdin); err != nil {
			return err
		}
		fmt.Fprintln(os.Stdout, "Account updated. Sign in with your password and authenticator.")
		return nil
	}
	if *resetMFA {
		operation = "recovery.mfa"
		paused, err := s.ResetMFAWithBackupRecovery(context.Background(), token)
		if err != nil {
			return err
		}
		if paused {
			fmt.Fprintln(os.Stdout, "Cleared saved backup credentials that the current server secret could not decrypt. Reconfigure S3 and Telegram in Settings or the deployment environment before resuming scheduled backups. Previously encrypted backups require their original server secret.")
		}
		fmt.Fprintln(os.Stdout, "MFA reset. Sign in with your password to enroll a new authenticator.")
		return nil
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	observer := observability.New(slog.Default(), nil)
	operation = "tracing.initialize"
	shutdownTracing, e := observer.EnableTracing(ctx, traceConfig)
	if e != nil {
		return e
	}
	defer func() {
		flush, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if err := shutdownTracing(flush); err != nil {
			observability.Error(flush, "trace_shutdown_failed", err)
		}
	}()
	shutdownMetrics, e := observability.EnableBackupOTLP(ctx, traceConfig, s.BackupMetrics)
	if e != nil {
		return e
	}
	defer func() {
		flush, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := shutdownMetrics(flush); err != nil {
			observability.Error(flush, "backup_metrics_shutdown_failed", err)
		}
	}()
	done := make(chan struct{})
	if !*noCapture {
		var captures sync.WaitGroup
		for range workers {
			captures.Go(func() { worker(ctx, s, observer) })
		}
		go func() { captures.Wait(); close(done) }()
	} else {
		close(done)
	}
	// Workers must stop before the deferred store close, on every return path.
	defer func() { stop(); <-done }()
	handler := server.New(s, token, origin, os.Getenv("POCKETMARK_SECURE_COOKIE") == "true" || strings.HasPrefix(origin, "https://"), observer)
	operation = "config.rate_limit"
	if e = handler.SetRateLimit(rate, burst); e != nil {
		return e
	}
	operation = "config.trusted_proxies"
	if e = handler.SetTrustedProxies(os.Getenv("POCKETMARK_TRUSTED_PROXIES")); e != nil {
		return e
	}
	operation = "config.backup"
	backupEnv, e := backup.ReadEnvironment(os.Getenv)
	if e != nil {
		return e
	}
	if e = handler.ConfigureBackups(ctx, backupEnv); e != nil {
		return e
	}
	taggingDone := make(chan struct{})
	go func() { defer close(taggingDone); handler.AITagWorker(ctx, !*noCapture) }()
	defer func() { stop(); <-taggingDone }()
	backupDone := make(chan struct{})
	go func() { defer close(backupDone); handler.BackupWorker(ctx) }()
	defer func() { stop(); <-backupDone }()
	operation = "http.serve"
	srv := &http.Server{Addr: *addr, Handler: handler, ErrorLog: observability.HTTPErrorLog(), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second, WriteTimeout: 60 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16 * 1024}
	errCh := make(chan error, 1)
	go func() {
		observability.Log(ctx, slog.LevelInfo, "server_started", "Pocketmark listening on "+*addr, "listen", *addr, "capture_enabled", !*noCapture, "capture_workers", workers, "otel_enabled", traceConfig.Enabled)
		errCh <- srv.ListenAndServe()
	}()
	select {
	case e = <-errCh:
		stop()
	case <-ctx.Done():
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	forced := shutdownHTTP(shutdown, srv)
	<-done
	stopped := "Pocketmark stopped gracefully"
	if forced {
		stopped = "Pocketmark stopped after forcing open connections closed"
	}
	observability.Log(context.Background(), slog.LevelInfo, "server_stopped", stopped, "forced", forced)
	if e != nil && !errors.Is(e, http.ErrServerClosed) {
		return fault.Cause("server", "http_server_failed", "HTTP server stopped unexpectedly", e)
	}
	return nil
}
func shutdownHTTP(ctx context.Context, srv *http.Server) bool {
	if err := srv.Shutdown(ctx); err != nil {
		observability.Error(context.Background(), "server_shutdown_failed", fault.Wrap("http.shutdown", err))
		if closeErr := srv.Close(); closeErr != nil {
			observability.Error(context.Background(), "server_close_failed", fault.Wrap("http.close", closeErr))
		}
		return true
	}
	return false
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// maxCaptureWorkers leaves one of the four pooled connections (store.Open) to
// HTTP and other workers while every capture commits; each capture also holds
// up to a few MiB of page, image and reader buffers.
const maxCaptureWorkers = 3

// captureDeadline bounds one fetch well inside the two-minute reservation that
// Store.Next grants, leaving time to commit the result.
const captureDeadline = 90 * time.Second

// captureWorkers parses POCKETMARK_CAPTURE_WORKERS; captures mostly wait on the
// network, so two workers roughly double throughput for a small memory cost.
func captureWorkers(raw string) (int, error) {
	if raw == "" {
		return 2, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1 || n > maxCaptureWorkers {
		return 0, fault.New("configuration", "invalid_capture_workers", fmt.Sprintf("POCKETMARK_CAPTURE_WORKERS must be an integer from 1 to %d", maxCaptureWorkers))
	}
	return n, nil
}

func worker(ctx context.Context, s *store.Store, observer *observability.Observer) {
	captureWorker(ctx, s, observer, capture.Fetch)
}

// panickedCapture is the failure saved on a link whose capture panicked. Marking
// it failed stops the expired reservation from re-running it every two minutes.
var panickedCapture = fault.Cause("capture", "worker_panic", "Capture stopped on an internal error; retry it, or report the worker_panic log record", observability.ErrWorkerPanic)

func captureWorker(ctx context.Context, s *store.Store, observer *observability.Observer, fetch func(context.Context, string) (capture.Result, error)) {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	observer.Beat(observability.WorkerCapture)
	wait := func() bool {
		select {
		case <-ctx.Done():
			return false
		case <-ticker.C:
			return true
		}
	}
	for {
		if ctx.Err() != nil {
			return
		}
		l, e := s.Next(ctx)
		if errors.Is(e, sql.ErrNoRows) {
			observer.Beat(observability.WorkerCapture)
			if !wait() {
				return
			}
			continue
		}
		if e != nil {
			if ctx.Err() != nil {
				return
			}
			observer.QueueError(ctx, e)
			if !wait() {
				return
			}
			continue
		}
		captureCtx, finish := observer.Capture(ctx, l.ID)
		var fetchErr error
		panicked := observer.Recover(captureCtx, observability.WorkerCapture, func() error {
			var result capture.Result
			// End the fetch inside the reservation, so its host stays busy until done.
			fetchCtx, cancel := context.WithTimeout(captureCtx, captureDeadline)
			result, fetchErr = fetch(fetchCtx, l.URL)
			cancel()
			if ctx.Err() != nil {
				return nil
			} // processing jobs are recovered at the next start.
			e = s.Finish(captureCtx, l, result, fetchErr)
			return nil
		})
		if panicked != nil {
			fetchErr = panickedCapture
			e = s.Finish(captureCtx, l, capture.Result{}, fetchErr)
		}
		if ctx.Err() != nil {
			finish(fetchErr, nil)
			return
		}
		finish(fetchErr, e)
		if panicked == nil && e == nil {
			// A recovered panic is not activity: a loop that panics on every job goes stale.
			observer.Beat(observability.WorkerCapture)
		}
		if panicked != nil && !wait() {
			return
		}
	}
}
