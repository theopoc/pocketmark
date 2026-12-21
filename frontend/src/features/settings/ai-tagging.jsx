import { useCallback, useEffect, useRef, useState } from "react";
import { Icon } from "../../components/icon";
import { Button } from "../../components/ui/button";
import { Input } from "../../components/ui/input";
import { Picker } from "../../components/ui/picker";
import { Textarea } from "../../components/ui/textarea";
import { renderRegion } from "../../lib/render";
import "./ai-tagging.css";

const base = "/api/ai-tagging";
const statuses = {
  running: "Scanning",
  paused: "Scan paused",
  completed: "Scan complete",
};
const providers = {
  chatgpt: "ChatGPT plan",
  claude: "Claude API",
};
const reasons = {
  chatgpt: {
    quota: "Your ChatGPT plan has reached its usage limit.",
    reconnect:
      "Disconnect the saved ChatGPT plan, then reconnect to continue tagging.",
  },
  claude: {
    quota: "Your Anthropic API rate or spending limit has been reached.",
    reconnect:
      "Disconnect the saved API key, then save a valid key to continue tagging.",
  },
  error: "Tagging stopped after a provider error.",
};
const bookmarks = (n) => n + (n === 1 ? " bookmark" : " bookmarks");

function SettingRow({ title, description, children }) {
  return (
    <div className="account-setting-row">
      <div>
        <h2>{title}</h2>
        <p>{description}</p>
      </div>
      {children && <div className="account-row-actions">{children}</div>}
    </div>
  );
}

// The server counts characters (code points), not UTF-16 units.
export function promptState(draft, saved, defaultPrompt, max) {
  const text = draft.trim();
  const length = [...text].length;
  const effective = saved || defaultPrompt;
  return {
    length,
    tooLong: length > max,
    dirty: text !== effective.trim(),
    custom: Boolean(saved),
  };
}

export function TaggingPrompt({
  prompt,
  defaultPrompt,
  max,
  disabled,
  busy,
  onSave,
}) {
  const [draft, setDraft] = useState(prompt || defaultPrompt);
  const state = promptState(draft, prompt, defaultPrompt, max);
  const isDefault = draft.trim() === defaultPrompt.trim();
  return (
    <form
      className="ai-connect ai-prompt"
      onSubmit={(event) => {
        event.preventDefault();
        onSave(isDefault ? "" : draft.trim());
      }}
    >
      <label htmlFor="ai-prompt">Instructions for the model</label>
      <Textarea
        id="ai-prompt"
        rows={7}
        spellCheck
        aria-describedby="ai-prompt-hint ai-prompt-count ai-prompt-error"
        aria-invalid={state.tooLong || !draft.trim() || undefined}
        placeholder={defaultPrompt}
        value={draft}
        onChange={(event) => setDraft(event.target.value)}
      />
      <p id="ai-prompt-hint">
        Pocketmark adds its own rules for the answer format, the tag limit and
        untrusted bookmark text. Tags are always created in English.
      </p>
      <p id="ai-prompt-count">
        {state.length} of {max} characters
      </p>
      <p id="ai-prompt-error" role="alert" className="form-error">
        {state.tooLong
          ? "Shorten the prompt to save it."
          : !draft.trim()
            ? "Enter instructions or reset to default."
            : ""}
      </p>
      <div className="account-row-actions">
        <Button
          type="submit"
          variant="default"
          disabled={disabled || !state.dirty || state.tooLong || !draft.trim()}
        >
          {busy === "prompt" ? "Saving…" : "Save prompt"}
        </Button>
        <Button
          type="button"
          variant="outline"
          disabled={disabled || (!state.custom && isDefault)}
          onClick={() => {
            setDraft(defaultPrompt);
            if (state.custom) onSave("");
            // The button becomes disabled; keep keyboard focus in the form.
            else document.getElementById("ai-prompt")?.focus();
          }}
        >
          Reset to default
        </Button>
      </div>
    </form>
  );
}

function AITagging({ api }) {
  const [data, setData] = useState(null);
  const [busy, setBusy] = useState("");
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [login, setLogin] = useState("");
  const [callback, setCallback] = useState("");
  const [models, setModels] = useState(null);
  const [choice, setChoice] = useState(null);
  const [apiKey, setApiKey] = useState("");
  const [failed, setFailed] = useState("");
  const [test, setTest] = useState(null);
  const [refocus, setRefocus] = useState(null);
  const session = useRef(null);
  const signInLink = useRef(null);
  const version = useRef(0);
  useEffect(() => {
    if (login) signInLink.current?.focus();
  }, [login]);
  // Controls that unmount or become disabled during a request drop focus to the page.
  useEffect(() => {
    if (!refocus || busy) return;
    for (const id of refocus) {
      const node = document.getElementById(id);
      if (node && !node.disabled) {
        node.focus();
        break;
      }
    }
    setRefocus(null);
  }, [refocus, busy]);
  const refresh = useCallback(
    async (signal) => {
      const request = ++version.current;
      const state = await api(base, { signal });
      if (!signal.aborted && request === version.current) setData(state);
      return state;
    },
    [api],
  );

  useEffect(() => {
    const controller = new AbortController();
    session.current = controller;
    refresh(controller.signal).catch((err) => {
      if (!controller.signal.aborted) setError(err.message);
    });
    return () => controller.abort();
  }, [refresh]);

  const scan = data?.scan;
  const active = data?.provider || "chatgpt";
  const shown = choice || active;
  const claudeConnected = Boolean(data?.claude?.connected);
  const activeConnected =
    active === "claude" ? claudeConnected : data?.connected;
  const reason = data?.blocked || scan?.reason;
  const activeScan = ["running", "paused"].includes(scan?.status);
  const pendingNew = (data?.remaining || 0) - (scan?.remaining || 0);
  useEffect(() => {
    if (!data?.enabled || busy || error) return;
    if (!activeScan && !data.remaining) return;
    const { signal } = session.current;
    const request = version.current;
    const timer = setTimeout(() => {
      if (!signal.aborted && request === version.current)
        refresh(signal).catch((err) => {
          if (!signal.aborted) setError(err.message);
        });
    }, 5000);
    return () => clearTimeout(timer);
  }, [data, busy, error, activeScan, refresh]);

  async function action(name, body = {}) {
    if (busy) return;
    const { signal } = session.current;
    version.current++;
    setBusy(name);
    setFailed("");
    setError("");
    setNotice("");
    setTest(null);
    try {
      const post = (path, payload) =>
        api(base + "/" + path, {
          method: "POST",
          body: JSON.stringify(payload),
          signal,
        });
      if (name === "refresh") {
        await refresh(signal);
        return;
      }
      const result = await post(name, body);
      if (signal.aborted) return;
      if (name === "connect-claude" || name === "provider") {
        setChoice(null);
        setApiKey("");
        setModels(null);
        setRefocus(
          name === "provider"
            ? ["ai-provider-trigger"]
            : ["ai-model-trigger", "ai-claude-disconnect"],
        );
      }
      if (name === "connect") {
        const url = new URL(result.url);
        if (
          url.origin !== "https://auth.openai.com" ||
          url.username ||
          url.password
        )
          throw new Error("ChatGPT returned an unexpected sign-in address.");
        setLogin(url.href);
        return;
      }
      if (name === "finish" || name === "disconnect") {
        setLogin("");
        setCallback("");
        setModels(null);
        setChoice(null);
      }
      if (name === "test")
        setTest({
          ok: true,
          text: "Connection works. The model tagged a fictional bookmark.",
        });
      if (name === "models") {
        setModels(result.models);
        return;
      }
      if (name === "model") setNotice("Model saved.");
      if (name === "prompt") {
        setNotice(body.prompt ? "Prompt saved." : "Default prompt restored.");
        // The disabled buttons would otherwise drop focus to the page.
        setRefocus(["ai-prompt"]);
      }
      await refresh(signal);
      if (
        ["finish", "connect-claude", "provider"].includes(name) &&
        !signal.aborted
      ) {
        const catalog = await post("models", {});
        if (!signal.aborted) setModels(catalog.models);
      }
    } catch (err) {
      if (signal.aborted) return;
      let message =
        err.status === 502
          ? "The provider request failed. Check the connection and try again."
          : err.message;
      if (name === "disconnect" && body.provider !== "claude") {
        try {
          const current = await refresh(signal);
          if (!current.connected && !current.connectionIssue) {
            setLogin("");
            setCallback("");
            setModels(null);
            message =
              "Disconnected from Pocketmark. Check connected apps in ChatGPT to revoke any remaining access.";
          }
        } catch {
          // Keep the error and let the owner refresh the connection status.
        }
      }
      if (!signal.aborted && name === "test")
        setTest({ ok: false, text: message });
      else if (!signal.aborted) {
        setError(message);
        setFailed(name);
        if (name === "connect-claude") setRefocus(["ai-api-key"]);
        if (name === "provider") setRefocus(["ai-provider-trigger"]);
      }
    } finally {
      if (!signal.aborted) setBusy("");
    }
  }

  const disabled = Boolean(busy);
  const ready = activeConnected && data?.model;
  const canResume = data?.enabled && (reason === "quota" || reason === "error");
  const reasonText =
    reason === "error"
      ? reasons.error
      : reasons[active]?.[reason] || "Tagging is paused.";
  const retryTime = scan?.resumeAt && new Date(scan.resumeAt);
  const savedModel =
    models?.find((m) => m.id === data?.model)?.name || data?.model;
  return (
    <div className="ai-settings">
      <p role="alert" className="form-error">
        {error}
      </p>
      {!data && !error && <p role="status">Loading tagging settings…</p>}
      {error && failed !== "connect-claude" && (
        <Button
          type="button"
          variant="outline"
          disabled={disabled}
          onClick={() => action("refresh")}
        >
          Refresh status
        </Button>
      )}
      {data && (
        <>
          <SettingRow
            title="Provider"
            description="Choose how Pocketmark reaches a model. Changing the provider pauses tagging until you pick a model."
          >
            <Picker
              id="ai-provider"
              label="Tagging provider"
              value={shown}
              disabled={disabled}
              onChange={(event) => {
                const next = event.target.value;
                const linked =
                  next === "claude" ? claudeConnected : data.connected;
                if (next === active) setChoice(null);
                else if (linked) action("provider", { provider: next });
                else setChoice(next);
              }}
            >
              {Object.entries(providers).map(([id, name]) => (
                <option key={id} value={id}>
                  {name}
                </option>
              ))}
            </Picker>
          </SettingRow>
          {shown !== active && (
            <p role="status" className="ai-message">
              {providers[active]} stays active until{" "}
              {shown === "claude"
                ? "the API key is saved"
                : "the connection is finished"}
              .
            </p>
          )}
          {shown === "claude" && (
            <SettingRow
              title="Claude API"
              description={
                data.claude?.connectionIssue
                  ? "The saved API key could not be read. Disconnect it, then save the key again."
                  : claudeConnected
                    ? "API key saved. Requests are billed to your Anthropic account."
                    : "Paste an API key from the Anthropic Console. Pocketmark stores it encrypted and never shows it again."
              }
            >
              {(claudeConnected || data.claude?.connectionIssue) && (
                <Button
                  id="ai-claude-disconnect"
                  type="button"
                  variant="outline"
                  disabled={disabled}
                  onClick={() => action("disconnect", { provider: "claude" })}
                >
                  Disconnect
                </Button>
              )}
            </SettingRow>
          )}
          {shown === "claude" &&
            !claudeConnected &&
            !data.claude?.connectionIssue && (
              <form
                className="ai-connect"
                onSubmit={(event) => {
                  event.preventDefault();
                  action("connect-claude", { apiKey: apiKey.trim() });
                }}
              >
                <label htmlFor="ai-api-key">Anthropic API key</label>
                <Input
                  id="ai-api-key"
                  type="password"
                  autoComplete="off"
                  spellCheck={false}
                  maxLength={512}
                  required
                  value={apiKey}
                  onChange={(event) => setApiKey(event.target.value)}
                />
                <div className="account-row-actions">
                  <Button
                    type="submit"
                    variant="default"
                    disabled={disabled || !apiKey.trim()}
                  >
                    {busy === "connect-claude" ? "Checking…" : "Save API key"}
                  </Button>
                </div>
              </form>
            )}
          {shown === "chatgpt" && (
            <SettingRow
              title="ChatGPT plan"
              description={
                data.connectionIssue
                  ? "The saved connection could not be read. Disconnect it, then connect ChatGPT again."
                  : data.connected
                    ? "Connected to ChatGPT."
                    : "Connect your account to use its plan allowance."
              }
            >
              {!data.connected && !data.connectionIssue && !login && (
                <>
                  <Button
                    type="button"
                    variant="default"
                    disabled={disabled}
                    onClick={() => action("connect")}
                  >
                    {data.registered ||
                    (active === "chatgpt" && reason === "reconnect")
                      ? "Reconnect ChatGPT"
                      : "Connect ChatGPT"}
                  </Button>
                  {data.registered && (
                    <Button
                      type="button"
                      variant="outline"
                      disabled={disabled}
                      onClick={() => action("connect", { newAccount: true })}
                    >
                      Use another ChatGPT account
                    </Button>
                  )}
                </>
              )}
              {(data.connected || data.connectionIssue) && (
                <Button
                  type="button"
                  variant="outline"
                  disabled={disabled}
                  onClick={() => action("disconnect", { provider: "chatgpt" })}
                >
                  Disconnect
                </Button>
              )}
            </SettingRow>
          )}
          {shown === "chatgpt" && login && (
            <form
              className="ai-connect"
              onSubmit={(event) => {
                event.preventDefault();
                const value = callback.trim();
                setCallback("");
                action("finish", { callback: value });
              }}
            >
              <Button asChild variant="outline">
                <a
                  ref={signInLink}
                  href={login}
                  target="_blank"
                  rel="noreferrer"
                >
                  Continue with ChatGPT{" "}
                  <span className="sr-only">(opens a new tab)</span>
                </a>
              </Button>
              <p id="ai-return-hint">
                Approve access, then copy the full return address from your
                browser’s address bar. The local return page may not load.
              </p>
              <label htmlFor="ai-return">Return address</label>
              <Input
                id="ai-return"
                aria-describedby="ai-return-hint"
                type="password"
                autoComplete="off"
                spellCheck={false}
                maxLength={8192}
                required
                value={callback}
                onChange={(event) => setCallback(event.target.value)}
              />
              <div className="account-row-actions">
                <Button
                  type="submit"
                  variant="default"
                  disabled={disabled || !callback.trim()}
                >
                  Finish connection
                </Button>
                <Button
                  type="button"
                  variant="outline"
                  disabled={disabled}
                  onClick={() => {
                    setLogin("");
                    setCallback("");
                  }}
                >
                  Cancel
                </Button>
              </div>
            </form>
          )}
          {shown === active && activeConnected && (
            <>
              <SettingRow
                title="Model"
                description={
                  savedModel ||
                  (active === "claude"
                    ? "Select a Claude model available to your API key."
                    : "Select a model available on your ChatGPT plan.")
                }
              >
                {models?.length > 0 && (
                  <Picker
                    id="ai-model"
                    label="Tagging model"
                    value={data.model || ""}
                    disabled={disabled}
                    onChange={(event) =>
                      action("model", { model: event.target.value })
                    }
                  >
                    <option value="" disabled>
                      Select a model
                    </option>
                    {models.map((model) => (
                      <option key={model.id} value={model.id}>
                        {model.name}
                      </option>
                    ))}
                    {data.model &&
                      !models.some((model) => model.id === data.model) && (
                        <option value={data.model} disabled>
                          {data.model} (unavailable)
                        </option>
                      )}
                  </Picker>
                )}
                {!models?.length && (
                  <Button
                    type="button"
                    variant="outline"
                    disabled={disabled}
                    onClick={() => action("models")}
                  >
                    {models
                      ? "Refresh models"
                      : data.model
                        ? "Change model"
                        : "Choose model"}
                  </Button>
                )}
                <Button
                  type="button"
                  variant="outline"
                  disabled={disabled || !data.model}
                  onClick={() => action("test")}
                >
                  {busy === "test" ? "Testing…" : "Test connection"}
                </Button>
              </SettingRow>
              <p
                role="status"
                className={"ai-test" + (test?.ok === false ? " failed" : "")}
              >
                {test && (
                  <>
                    <Icon name={test.ok ? "circle-check" : "circle-alert"} />
                    {test.text}
                  </>
                )}
              </p>
              {models?.length === 0 && (
                <p role="status">No models are available for this account.</p>
              )}
            </>
          )}
          <SettingRow
            title="Tagging prompt"
            description={
              data.prompt
                ? "Your instructions guide how the model chooses tags."
                : "The default instructions guide how the model chooses tags. Edit them to suit your library."
            }
          />
          <TaggingPrompt
            key={data.prompt}
            prompt={data.prompt || ""}
            defaultPrompt={data.defaultPrompt || ""}
            max={data.promptMaxLength || 4000}
            disabled={disabled}
            busy={busy}
            onSave={(prompt) => action("prompt", { prompt })}
          />
          <SettingRow
            title="Automatic tagging"
            description="For new untagged links, Pocketmark sends existing tag names, the domain, title, description and a short excerpt from the public page when available."
          >
            <Button
              type="button"
              variant={data.enabled ? "outline" : "default"}
              disabled={disabled || (!ready && !data.enabled)}
              onClick={() => action(data.enabled ? "pause" : "enable")}
            >
              {data.enabled
                ? "Pause automatic tagging"
                : "Enable automatic tagging"}
            </Button>
          </SettingRow>
          <SettingRow
            title="Untagged bookmarks"
            description="Scan existing links, including imports and browser sync. A new scan also checks bookmarks whose tags you removed."
          >
            <Button
              type="button"
              variant="outline"
              disabled={
                disabled ||
                !ready ||
                !data.enabled ||
                !data.eligible ||
                activeScan ||
                Boolean(reason)
              }
              onClick={() => action("scan")}
            >
              Classify {bookmarks(data.eligible)}
            </Button>
          </SettingRow>
          {(statuses[scan?.status] || reason || data.remaining > 0) && (
            <section
              className="ai-progress"
              aria-labelledby="ai-progress-title"
            >
              <h2 id="ai-progress-title">
                {statuses[scan?.status] || "Tagging activity"}
              </h2>
              {statuses[scan?.status] && (
                <progress
                  aria-labelledby="ai-progress-title"
                  value={scan.processed}
                  max={Math.max(scan.processed + scan.remaining, 1)}
                />
              )}
              <p role="status">
                {statuses[scan?.status]
                  ? `${scan.processed} processed · ${scan.remaining} remaining`
                  : `${bookmarks(data.remaining)} pending`}
              </p>
              {statuses[scan?.status] && pendingNew > 0 && (
                <p>{bookmarks(pendingNew)} pending outside this scan.</p>
              )}
              {reason && (
                <p>
                  {reasonText}{" "}
                  {reason === "quota" && (
                    <>
                      <a
                        href={
                          active === "claude"
                            ? "https://console.anthropic.com/settings/billing"
                            : "https://chatgpt.com/settings/usage"
                        }
                        target="_blank"
                        rel="noreferrer"
                      >
                        {active === "claude"
                          ? "Manage API billing"
                          : "Manage plan usage"}
                        <span className="sr-only"> (opens a new tab)</span>
                      </a>
                      .{" "}
                    </>
                  )}
                  {retryTime && !Number.isNaN(retryTime.getTime()) && (
                    <>
                      Scheduled to resume{" "}
                      <time dateTime={retryTime.toISOString()}>
                        {retryTime.toLocaleString()}
                      </time>
                      .
                    </>
                  )}
                </p>
              )}
              {canResume && (
                <Button
                  type="button"
                  variant="outline"
                  disabled={disabled || !ready}
                  onClick={() => action("resume")}
                >
                  Resume tagging
                </Button>
              )}
            </section>
          )}
          <p role="status" className="ai-message">
            {notice}
          </p>
        </>
      )}
    </div>
  );
}

export function showAITagging(node, visible, api) {
  if (node) renderRegion(node, visible ? <AITagging api={api} /> : null);
}
