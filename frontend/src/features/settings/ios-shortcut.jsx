import { useEffect, useRef, useState } from "react";
import { renderRegion } from "../../lib/render";
import { Button } from "../../components/ui/button";
import { Input } from "../../components/ui/input";

function IOSShortcut({ api, toast, created, openKeys }) {
  const [code, setCode] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const input = useRef(null);
  const alive = useRef(false);
  useEffect(() => {
    alive.current = true;
    return () => {
      alive.current = false;
    };
  }, []);
  async function create() {
    if (busy) return;
    setBusy(true);
    setError("");
    try {
      const { token } = await api("/api/tokens", {
        method: "POST",
        body: JSON.stringify({
          name: "iOS shortcut",
          profile: "capture",
          expiresAt: 0,
        }),
      });
      created();
      if (alive.current)
        setCode(JSON.stringify({ server: location.origin, key: token }));
    } catch (failure) {
      if (alive.current) setError(failure.message);
    } finally {
      if (alive.current) setBusy(false);
    }
  }
  async function copy() {
    try {
      await navigator.clipboard.writeText(code);
      toast("Connection code copied.");
    } catch {
      if (!input.current) return;
      input.current.type = "text";
      input.current.focus();
      input.current.select();
      toast("Select and copy the connection code.");
    }
  }
  return (
    <>
      <h2 id="ios-shortcut-title">Save from iPhone or iPad</h2>
      <p className="small muted">
        Add Pocketmark to the share sheet with a shortcut. Open this page on
        your iPhone or iPad, then follow these steps.
      </p>
      <ol className="setup-steps">
        <li>
          Create a connection code. It contains this server’s address and a new{" "}
          <strong>Editor</strong> API key that does not expire.
          {code ? (
            <>
              <label htmlFor="ios-shortcut-code">Connection code</label>
              <div className="copy-field">
                <Input
                  id="ios-shortcut-code"
                  ref={input}
                  type="password"
                  readOnly
                  autoFocus
                  autoComplete="off"
                  spellCheck="false"
                  aria-describedby="ios-shortcut-once"
                  value={code}
                />
                <Button className="button subtle" type="button" onClick={copy}>
                  Copy code
                </Button>
              </div>
              <p id="ios-shortcut-once" className="small muted">
                Treat this code like a password. It disappears when you leave
                this page.
              </p>
            </>
          ) : (
            <div className="copy-field">
              <Button
                className="button subtle"
                type="button"
                aria-disabled={busy}
                onClick={create}
              >
                Create connection code
              </Button>
            </div>
          )}
          {error && (
            <p className="form-error" role="alert">
              {error}
            </p>
          )}
        </li>
        <li>
          Download the shortcut, then open it from your browser’s downloads.
          <div className="copy-field">
            <a
              className="button subtle"
              href="/Pocketmark.shortcut"
              download="Pocketmark.shortcut"
            >
              Download shortcut
            </a>
          </div>
        </li>
        <li>
          Choose <strong>Set Up Shortcut</strong>, paste the code and add the
          shortcut. Share a link and choose <strong>Pocketmark</strong> to save
          it to Inbox.
        </li>
      </ol>
      <p className="small muted">
        To disconnect a device, disable its <strong>iOS shortcut</strong> key in{" "}
        <a
          href="/?settings=api-keys"
          onClick={(event) => {
            event.preventDefault();
            openKeys();
          }}
        >
          API keys
        </a>
        .
      </p>
    </>
  );
}

export function showIOSShortcut(node, visible, props) {
  renderRegion(node, visible ? <IOSShortcut {...props} /> : null);
}
