import { useEffect, useRef, useState } from "react";
import { renderRegion } from "../../lib/render";
import { Button } from "../../components/ui/button";
import { Input } from "../../components/ui/input";

function CopyField({ id, label, value, toast, ...props }) {
  const input = useRef(null);
  async function copy() {
    try {
      await navigator.clipboard.writeText(value);
      toast(`${label} copied.`);
    } catch {
      if (!input.current) return;
      input.current.type = "text";
      input.current.focus();
      input.current.select();
      toast("Select and copy the value.");
    }
  }
  return (
    <>
      <label htmlFor={id}>{label}</label>
      <div className="copy-field">
        <Input
          {...props}
          id={id}
          ref={input}
          readOnly
          autoComplete="off"
          spellCheck="false"
          value={value}
        />
        <Button
          className="button subtle"
          type="button"
          aria-label={`Copy ${label}`}
          onClick={copy}
        >
          Copy
        </Button>
      </div>
    </>
  );
}

function IOSShortcut({ api, toast, created, openKeys }) {
  const [key, setKey] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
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
      if (alive.current) setKey(token);
    } catch (failure) {
      if (alive.current) setError(failure.message);
    } finally {
      if (alive.current) setBusy(false);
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
          Create an API key for the shortcut. It has the <strong>Editor</strong>{" "}
          role and does not expire.
          {key ? (
            <>
              <CopyField
                id="ios-shortcut-server"
                label="Server address"
                value={location.origin}
                toast={toast}
                autoFocus
              />
              <CopyField
                id="ios-shortcut-key"
                label="API key"
                type="password"
                aria-describedby="ios-shortcut-once"
                value={key}
                toast={toast}
              />
              <p id="ios-shortcut-once" className="small muted">
                Treat this key like a password. It disappears when you leave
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
                Create API key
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
          Choose <strong>Set Up Shortcut</strong> and enter the server address,
          then the API key. Copy each one from this page, keeping it open until
          you finish. Add the shortcut, then share a link and choose{" "}
          <strong>Pocketmark</strong> to save it to Inbox.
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
