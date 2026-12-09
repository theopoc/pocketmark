-- 0: saved, edited or retried by the owner; 1: imports, sync and bulk recapture.
-- Owner requests are claimed first, so a large import never delays a fresh save.
-- capture_retries counts automatic retries of transient failures since the
-- capture was last requested; capture_not_before delays the next one.
ALTER TABLE links
    ADD COLUMN capture_priority smallint NOT NULL DEFAULT 0 CHECK (capture_priority IN (0, 1)),
    ADD COLUMN capture_retries smallint NOT NULL DEFAULT 0 CHECK (capture_retries >= 0),
    ADD COLUMN capture_not_before timestamptz;

-- A backlog present at upgrade is most likely an import: let new saves pass it.
UPDATE links SET capture_priority = 1 WHERE status IN ('pending','processing');

-- Any requeue other than an automatic retry (which increments capture_retries)
-- starts over: manual retry, URL change, sync, or an older replica's writes.
CREATE FUNCTION reset_capture_retry() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    NEW.capture_retries := 0;
    NEW.capture_not_before := NULL;
    RETURN NEW;
END;
$$;
CREATE TRIGGER reset_capture_retry BEFORE UPDATE OF status, url ON links
    FOR EACH ROW WHEN (NEW.status = 'pending' AND NEW.capture_retries = OLD.capture_retries
        AND (OLD.status IS DISTINCT FROM 'pending' OR NEW.url IS DISTINCT FROM OLD.url))
    EXECUTE FUNCTION reset_capture_retry();

-- Claims walk unfinished captures by priority then id, skipping busy hosts and
-- delayed retries, without reading the finished library.
DROP INDEX links_capture_claim;
CREATE INDEX links_capture_claim ON links(capture_priority, id) WHERE status IN ('pending','processing');
