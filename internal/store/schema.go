package store

import (
	"context"
	_ "embed"
	"fmt"
	"pocketmark/internal/fault"
)

//go:embed migrations/001_initial.sql
var initialSchema string

//go:embed migrations/002_mfa_challenges.sql
var challengeSchema string

//go:embed migrations/003_session_addresses.sql
var sessionAddressSchema string

//go:embed migrations/004_backup.sql
var backupSchema string

//go:embed migrations/005_ai_tagging.sql
var aiTagSchema string

//go:embed migrations/006_reader_archive.sql
var readerArchiveSchema string

//go:embed migrations/007_ai_provider.sql
var aiProviderSchema string

//go:embed migrations/008_capture_queue.sql
var captureQueueSchema string

//go:embed migrations/009_ai_tag_prompt.sql
var aiTagPromptSchema string

//go:embed migrations/010_capture_host.sql
var captureHostSchema string

//go:embed migrations/011_capture_scheduling.sql
var captureSchedulingSchema string

func (s *Store) initializeSchema(ctx context.Context) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// Serialize first startup and future migrations across application replicas.
	if _, err = tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(1678904017)"); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "CREATE TABLE IF NOT EXISTS pocketmark_migrations(version integer PRIMARY KEY)"); err != nil {
		return err
	}
	var version int
	if err = tx.QueryRowContext(ctx, "SELECT COALESCE(max(version),0) FROM pocketmark_migrations").Scan(&version); err != nil {
		return err
	}
	switch version {
	case 0:
		if _, err = tx.ExecContext(ctx, initialSchema); err != nil {
			return fault.Cause("database", "initialize_postgresql_schema", "PostgreSQL schema step failed: initialize PostgreSQL schema", err)
		}
		if _, err = tx.ExecContext(ctx, "INSERT INTO pocketmark_migrations VALUES(1)"); err != nil {
			return err
		}
		fallthrough
	case 1:
		if _, err = tx.ExecContext(ctx, challengeSchema); err != nil {
			return fault.Cause("database", "migrate_mfa_challenges", "PostgreSQL schema step failed: migrate MFA challenges", err)
		}
		if _, err = tx.ExecContext(ctx, "INSERT INTO pocketmark_migrations VALUES(2)"); err != nil {
			return err
		}
		fallthrough
	case 2:
		if _, err = tx.ExecContext(ctx, sessionAddressSchema); err != nil {
			return fault.Cause("database", "migrate_session_addresses", "PostgreSQL schema step failed: migrate session addresses", err)
		}
		if _, err = tx.ExecContext(ctx, "INSERT INTO pocketmark_migrations VALUES(3)"); err != nil {
			return err
		}
		fallthrough
	case 3:
		if _, err = tx.ExecContext(ctx, backupSchema); err != nil {
			return fault.Cause("database", "migrate_scheduled_backups", "PostgreSQL schema step failed: migrate scheduled backups", err)
		}
		if _, err = tx.ExecContext(ctx, "INSERT INTO pocketmark_migrations VALUES(4)"); err != nil {
			return err
		}
		fallthrough
	case 4:
		if _, err = tx.ExecContext(ctx, aiTagSchema); err != nil {
			return fault.Cause("database", "migrate_ai_tagging", "PostgreSQL schema step failed: migrate AI tagging", err)
		}
		if _, err = tx.ExecContext(ctx, "INSERT INTO pocketmark_migrations VALUES(5)"); err != nil {
			return err
		}
		fallthrough
	case 5:
		if _, err = tx.ExecContext(ctx, readerArchiveSchema); err != nil {
			return fault.Cause("database", "migrate_article_reading_copies", "PostgreSQL schema step failed: migrate article reading copies", err)
		}
		if _, err = tx.ExecContext(ctx, "INSERT INTO pocketmark_migrations VALUES(6)"); err != nil {
			return err
		}
		fallthrough
	case 6:
		if _, err = tx.ExecContext(ctx, aiProviderSchema); err != nil {
			return fault.Cause("database", "migrate_ai_tagging_provider", "PostgreSQL schema step failed: migrate AI tagging provider", err)
		}
		if _, err = tx.ExecContext(ctx, "INSERT INTO pocketmark_migrations VALUES(7)"); err != nil {
			return err
		}
		fallthrough
	case 7:
		if _, err = tx.ExecContext(ctx, captureQueueSchema); err != nil {
			return fault.Cause("database", "migrate_capture_queue_age", "PostgreSQL schema step failed: migrate capture queue age", err)
		}
		if _, err = tx.ExecContext(ctx, "INSERT INTO pocketmark_migrations VALUES(8)"); err != nil {
			return err
		}
		fallthrough
	case 8:
		if _, err = tx.ExecContext(ctx, aiTagPromptSchema); err != nil {
			return fault.Cause("database", "migrate_ai_tagging_prompt", "PostgreSQL schema step failed: migrate AI tagging prompt", err)
		}
		if _, err = tx.ExecContext(ctx, "INSERT INTO pocketmark_migrations VALUES(9)"); err != nil {
			return err
		}
		fallthrough
	case 9:
		if _, err = tx.ExecContext(ctx, captureHostSchema); err != nil {
			return fault.Cause("database", "migrate_capture_host", "PostgreSQL schema step failed: migrate capture host", err)
		}
		if _, err = tx.ExecContext(ctx, "INSERT INTO pocketmark_migrations VALUES(10)"); err != nil {
			return err
		}
		fallthrough
	case 10:
		if _, err = tx.ExecContext(ctx, captureSchedulingSchema); err != nil {
			return fault.Cause("database", "migrate_capture_scheduling", "PostgreSQL schema step failed: migrate capture scheduling", err)
		}
		if _, err = tx.ExecContext(ctx, "INSERT INTO pocketmark_migrations VALUES(11)"); err != nil {
			return err
		}
	case 11:
	default:
		return fault.New("database", "schema_version_unsupported", fmt.Sprintf("database schema version %d is newer than this Pocketmark; upgrade Pocketmark", version))
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO ai_tag_settings(id) VALUES(1) ON CONFLICT DO NOTHING;
DELETE FROM mfa_challenges WHERE EXISTS(SELECT 1 FROM mfa WHERE restored=1);
DELETE FROM mfa_recovery WHERE EXISTS(SELECT 1 FROM mfa WHERE restored=1);
UPDATE mfa SET last_counter=greatest(last_counter,epoch_seconds()/30+1),restored=0 WHERE restored=1`); err != nil {
		return err
	}
	return tx.Commit()
}
