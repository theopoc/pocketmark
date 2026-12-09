-- Lowercase host of a capture URL, without userinfo or port. Captures of one host
-- run one at a time, so several capture workers never burst requests at one site.
-- Never NULL: a NULL would make the claim's "<> ALL(busy hosts)" test unknown.
CREATE FUNCTION capture_host(url text) RETURNS text LANGUAGE sql IMMUTABLE PARALLEL SAFE AS $$
    SELECT coalesce(lower(substring(url from '^[A-Za-z][A-Za-z0-9+.-]*://(?:[^/?#]*@)?(\[[^]/?#]*\]|[^:/?#]*)')), '')
$$;

-- Holds only running captures: the busy-host check stays cheap during a large import.
CREATE INDEX links_capture_running ON links(capture_host(url)) WHERE status = 'processing';

-- Claims walk unfinished captures in id order, skipping busy hosts, without
-- reading the finished library.
CREATE INDEX links_capture_claim ON links(id) WHERE status IN ('pending','processing');
