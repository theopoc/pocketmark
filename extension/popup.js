"use strict";
const $ = (id) => document.getElementById(id);
const { formats, websites, origin, validate } = Pocketmark;
// Chrome sizes action popups from their contents. Viewport-relative caps during
// that first measurement otherwise collapse the popup to Chrome's minimum size.
// Establish its preferred size first, then clamp to actual native resize events.
if (chrome.extension?.getViews({ type: "popup" }).includes(window)) {
  document.body.classList.add("native-popup");
  window.addEventListener("resize", () => {
    document.body.style.maxInlineSize = `${window.innerWidth}px`;
    document.body.style.maxBlockSize = `${window.innerHeight}px`;
  });
}
const collectionNameLimit = PocketmarkNameLimit.create($("collection-name"), $("collection-name-hint"));
let activeTab, connected = false, connecting = false, loaded = false, ready = false, settingsOpen = false, task = null, tags = [], collections = [], poll, tagTimer, tagQuery = 0, taskSignature, collectionSession = 0;
let recapture = null, failedCaptures = 0, recaptureSignature, recaptureListed;
let watchedJobId, closeTimer = null, stateRequest = 0, appliedState = 0;
function status(message, error = false, success = false) {
  const changed = $("status").textContent !== message;
  $("status").setAttribute("role", error ? "alert" : "status");
  $("status").setAttribute("aria-live", error ? "assertive" : "polite");
  $("status").textContent = message; $("status").className = error ? "notice error" : success ? "notice success" : "notice";
  if ((error || success) && changed) $("status").scrollIntoView?.({ block: "nearest" });
}
async function send(type, values = {}) {
  const response = await chrome.runtime.sendMessage({ type, ...values });
  if (!response?.ok) throw new Error(response?.error || "The extension could not respond. Reopen the popup.");
  return response.value;
}
function controls() {
  const running = task?.status === "running", paused = task?.status === "paused";
  const editing = connected && loaded && !settingsOpen && !running && !paused;
  $("editor").disabled = !editing || connecting;
  $("save-form").hidden = !editing;
  $("settings").hidden = !settingsOpen;
  $("save-footer").hidden = !editing;
  $("connect-footer").hidden = !settingsOpen;
  $("task-actions").hidden = settingsOpen || !paused;
  $("background-note").hidden = settingsOpen || !running;
  $("footer").hidden = !(editing || settingsOpen || running || paused);
  $("task").hidden = settingsOpen || !task || (task.status === "done" && (closeTimer !== null || task.fields.url !== activeTab?.url));
  $("recapture").hidden = settingsOpen || !connected || !(failedCaptures || recapture?.status === "running" || recapture?.problems.length);
  $("unsupported").hidden = settingsOpen || !ready || !connected || loaded || running || paused;
  $("connection-toggle").hidden = !connected;
  $("connection-toggle").textContent = settingsOpen ? "Back to bookmark" : "Connection";
  $("connection-toggle").setAttribute("aria-expanded", String(settingsOpen));
  $("connect").disabled = connecting || task?.status === "running";
  $("connect").textContent = connecting ? "Connecting…" : "Connect";
  globalThis.PocketmarkSelectors?.sync();
  captureHint();
}
function showSettings(open) {
  settingsOpen = open;
  controls();
}
function captureHint() {
  const count = Object.keys(formats).filter((mode) => $("capture-" + mode).checked).length;
  $("capture-count").textContent = count ? `${count} selected` : "Optional";
  $("save-hint").textContent = count ? `Bookmark + ${count} capture${count === 1 ? "" : "s"}` : "Bookmark only";
}
function renderTags() {
  $("selected-tags").replaceChildren();
  for (const tag of tags) {
    const item = document.createElement("li"), label = document.createElement("span"), button = document.createElement("button");
    label.className = "tag-name"; label.textContent = tag;
    button.type = "button"; button.setAttribute("aria-label", `Remove tag ${tag}`);
    const icon = document.createElementNS("http://www.w3.org/2000/svg", "svg"), line = document.createElementNS("http://www.w3.org/2000/svg", "path");
    icon.setAttribute("viewBox", "0 0 24 24"); icon.setAttribute("aria-hidden", "true"); line.setAttribute("d", "m7 7 10 10M17 7 7 17"); icon.append(line); button.append(icon);
    button.addEventListener("click", () => { tags = tags.filter((value) => value !== tag); renderTags(); $("tag-input").focus(); });
    item.append(label, button); $("selected-tags").append(item);
  }
}
function addTags() {
  clearTimeout(tagTimer); tagQuery++; tagOptions([]);
  $("tag-hint").textContent = "Press Enter or use commas to add tags.";
  tags = [...new Set([...tags, ...$("tag-input").value.split(",")].map(PocketmarkNameLimit.tagName).filter(Boolean))];
  $("tag-input").value = ""; renderTags();
}
function options(select, label, value) { const option = document.createElement("option"); option.textContent = label; option.value = value; select.append(option); }
function collectionPath(collection) {
  const names = [collection.name], seen = new Set([collection.id]);
  let parent = collections.find((value) => value.id === collection.parentId);
  while (parent && !seen.has(parent.id)) { names.unshift(parent.name); seen.add(parent.id); parent = collections.find((value) => value.id === parent.parentId); }
  return names.join(" / ");
}
function renderCollections(selected = "") {
  $("collection").replaceChildren(); $("collection-parent").replaceChildren();
  options($("collection"), "Inbox", ""); options($("collection-parent"), "Library root", "");
  for (const collection of [...collections].sort((a, b) => collectionPath(a).localeCompare(collectionPath(b)))) {
    options($("collection"), collectionPath(collection), collection.id); options($("collection-parent"), collectionPath(collection), collection.id);
  }
  $("collection").value = String(selected || "");
  globalThis.PocketmarkSelectors?.sync();
}
function tagOptions(values) {
  $("tag-options").replaceChildren();
  for (const tag of values) if (!tags.includes(tag.name)) options($("tag-options"), tag.name, tag.name);
  globalThis.PocketmarkSelectors?.refreshTags();
}
async function load() {
  loaded = false; controls();
  if (!activeTab?.url || !/^https?:\/\//i.test(activeTab.url)) { status("Open a regular http(s) page to save it.", true); return; }
  const data = await send("load", { tabId: activeTab.id });
  collections = data.collections;
  renderCollections(data.link?.collectionId);
  $("title").value = data.link?.title || activeTab.title || activeTab.url;
  tags = data.link?.tags || []; renderTags();
  tagOptions(data.tags);
  $("save").textContent = data.link ? "Save changes" : "Save bookmark";
  status(task && (task.status !== "done" || task.fields.url === activeTab?.url) ? "" : data.link ? "Already saved. Edit its title, collection or tags." : "Ready to save this page.");
  if (data.link && task?.status === "done" && task.server === data.server && task.fields.url === activeTab.url) status("Saved to Pocketmark.", false, true);
  loaded = true; controls();
}
function renderTask(job) {
  if (job && watchedJobId === job.id && (job.status === "done" || job.status === "paused")) {
    watchedJobId = null;
    closeAfterToast(job);
  }
  const signature = JSON.stringify(job);
  // Background polling must not recreate focused controls, re-announce the
  // same status or reopen a disclosure the user deliberately collapsed.
  if (signature === taskSignature) { controls(); return; }
  taskSignature = signature;
  const changedState = task?.status !== job?.status || task?.id !== job?.id;
  task = job;
  if (job) {
    $("task").setAttribute("data-state", job.status);
    if (changedState) $("task").open = job.status !== "done";
    $("task-heading").textContent = job.status === "done" ? (job.fields.url === activeTab?.url ? "Saved to Pocketmark" : "Previous save") : job.status === "paused" ? "Save needs attention" : "Saving to Pocketmark";
    const saved = job.items.filter((item) => item.status === "saved").length;
    $("task-count").textContent = job.items.length ? `${saved}/${job.items.length}` : "";
    $("task-count").setAttribute("aria-label", `${saved} of ${job.items.length} captures saved`);
    $("task-icon").setAttribute("d", job.status === "done" ? "m5 12 4 4L19 6" : job.status === "paused" ? "M12 4v9m0 5v1" : "M20 7v5h-5M4 17v-5h5M6 7a7 7 0 0 1 12-2l2 2M4 17l2 2a7 7 0 0 0 12-2");
    $("task-title").textContent = job.fields.title || job.fields.url;
    $("task-message").textContent = job.message;
    $("task-message").className = job.status === "paused" ? "error" : "";
    $("task-items").replaceChildren();
    for (const item of job.items) {
      const li = document.createElement("li");
      const label = { pending: "Waiting", capturing: "Capturing", ready: "Captured locally", uploading: "Uploading", saved: "Saved", failed: "Failed" }[item.status];
      const name = document.createElement("span"), state = document.createElement("span");
      name.textContent = formats[item.mode][0]; state.textContent = label; state.className = `item-state item-${item.status}`;
      li.append(name, state);
      if (item.error) { const error = document.createElement("span"); error.className = "item-error"; error.textContent = item.error; li.append(error); }
      $("task-items").append(li);
    }
    $("retry").hidden = job.status !== "paused";
    $("discard").hidden = job.status !== "paused";
    if (job.linkId && job.fields.url === activeTab?.url) $("save").textContent = "Save changes";
    if (changedState && ready) {
      if (closeTimer !== null) status("");
      else if (job.status === "done" && job.fields.url === activeTab?.url) status("Saved to Pocketmark.", false, true);
      else if (job.status === "paused") status(job.message, true);
      else status("");
    }
  }
  controls();
}
function closeAfterToast(job) {
  if (closeTimer !== null) return;
  const feedback = PocketmarkSaveToast.outcome(job, "popup");
  PocketmarkSaveToast.render(null, feedback, document.documentElement.dataset.theme);
  closeTimer = setTimeout(() => window.close(), feedback.duration);
}
function keepPopupOpen() {
  if (closeTimer === null) return;
  clearTimeout(closeTimer);
  closeTimer = null;
  controls();
}
window.addEventListener("click", keepPopupOpen, true);
window.addEventListener("keydown", keepPopupOpen, true);
async function submitTask(type, values, sourceURL) {
  keepPopupOpen();
  PocketmarkSaveToast.dismiss();
  const theme = document.documentElement.dataset.theme;
  let job;
  appliedState = ++stateRequest;
  try {
    job = await send(type, { ...values, tabId: activeTab?.id, theme });
  } catch (error) {
    status(error.message, true);
    const failedJob = type === "retry" ? task : null;
    closeAfterToast(failedJob);
    if (sourceURL === activeTab?.url) await PocketmarkSaveToast.showInTab(activeTab.id, sourceURL, PocketmarkSaveToast.outcome(failedJob), theme);
    return;
  }
  // Ignore snapshots taken before this attempt, including reads started
  // while the command was acquiring the worker's single-job lock.
  appliedState = ++stateRequest;
  watchedJobId = job.id;
  renderTask(job);
}
async function refresh() {
  const sequence = ++stateRequest;
  let job;
  try { job = await send("state"); }
  catch (error) {
    if (sequence <= appliedState) return;
    appliedState = sequence;
    throw error;
  }
  if (sequence <= appliedState) return;
  appliedState = sequence;
  renderTask(job);
}
function renderRecapture(state) {
  const signature = JSON.stringify([state, failedCaptures]);
  if (signature === recaptureSignature) return;
  recaptureSignature = signature;
  const finished = recapture?.status === "running" && state && state.status !== "running", started = !recapture && state;
  // Read before Stop is hidden, which drops its focus.
  const stopFocused = document.activeElement === $("recapture-stop");
  recapture = state;
  const running = state?.status === "running", problems = state?.problems || [];
  // The exact address wins: a tab opened for one page may have moved to another.
  const here = problems.find((problem) => problem.url === activeTab?.url) || problems.find((problem) => problem.tabId && problem.tabId === activeTab?.id);
  if (here || (running && started)) $("recapture").open = true;
  $("recapture").setAttribute("data-state", running ? "running" : "idle");
  $("recapture-heading").textContent = running ? "Recapturing failed captures" : "Failed captures";
  $("recapture-count").textContent = running ? `${state.done}/${state.total}` : String(failedCaptures || problems.length);
  $("recapture-count").setAttribute("aria-label", running ? `${state.done} of ${state.total} recaptured` : `${$("recapture-count").textContent} failed captures`);
  const result = state && !running ? `${state.saved} saved, ${problems.length} need${problems.length === 1 ? "s" : ""} attention.` : "";
  $("recapture-message").textContent = here ? `When the article is visible here, capture it for “${here.title || here.url}”.`
    : running ? `Capturing ${state.title}` : result ? [state.status === "stopped" ? "Stopped." : "", state.message, result].filter(Boolean).join(" ")
      : "Your server could not capture these bookmarks. Try again from this browser.";
  $("recapture-page").hidden = !here;
  $("recapture-page").value = here?.id || "";
  $("recapture-start").hidden = running;
  $("recapture-hint").hidden = running || Boolean(here);
  $("recapture-stop").hidden = !running;
  const listed = JSON.stringify(problems);
  if (listed !== recaptureListed) renderProblems(problems);
  recaptureListed = listed;
  controls();
  if (finished) {
    if (stopFocused) focusRecapture();
    void countFailed();
  }
}
// Buttons replace each other as a run starts and ends. Keep keyboard focus here.
function focusRecapture() {
  ["recapture-stop", "recapture-page", "recapture-start"].map($).find((button) => !button.hidden)?.focus();
}
function renderProblems(problems) {
  const focused = document.activeElement?.parentElement?.parentElement === $("recapture-items") ? document.activeElement.value : null;
  $("recapture-items").replaceChildren();
  for (const problem of problems) {
    const item = document.createElement("li"), name = document.createElement("span"), open = document.createElement("button"), reason = document.createElement("span");
    name.textContent = problem.title || problem.url;
    open.type = "button"; open.className = "text-button"; open.textContent = "Open"; open.value = problem.id;
    open.setAttribute("aria-label", `Open ${name.textContent}`);
    open.addEventListener("click", () => { void recaptureAction("recapture-open", { id: problem.id }); });
    reason.className = "item-error"; reason.textContent = problem.reason;
    item.append(name, open, reason); $("recapture-items").append(item);
    if (focused === String(problem.id)) open.focus();
  }
  if (focused && !problems.some((problem) => String(problem.id) === focused)) focusRecapture();
}
async function refreshRecapture() {
  if (connected) renderRecapture(await send("recapture-state"));
}
async function countFailed() {
  // A failed count only hides this optional section; saving still works.
  try { failedCaptures = await send("recapture-count") || 0; await refreshRecapture(); } catch {}
}
async function recaptureAction(type, values) {
  try { renderRecapture(await send(type, values)); return true; }
  catch (error) { status(error.message, true); return false; }
}
$("recapture-start").addEventListener("click", async () => {
  $("recapture-start").disabled = true;
  try {
    // Must stay the first call: Chrome only asks during the user's gesture.
    if (!await chrome.permissions.request(websites)) throw new Error("Access to websites was not granted. Nothing was recaptured.");
    if (await recaptureAction("recapture-start")) status("");
  } catch (error) { status(error.message, true); }
  finally { $("recapture-start").disabled = false; focusRecapture(); }
});
$("recapture-stop").addEventListener("click", async () => {
  $("recapture-stop").disabled = true;
  await recaptureAction("recapture-stop");
  $("recapture-stop").disabled = false;
  focusRecapture();
});
$("recapture-page").addEventListener("click", async () => {
  $("recapture-page").disabled = true;
  status("Capturing this page…");
  if (await recaptureAction("recapture-page", { id: Number($("recapture-page").value), tabId: activeTab.id })) {
    status("Page captured.", false, true);
    await countFailed();
  }
  $("recapture-page").disabled = false;
  focusRecapture();
});
async function finishConnection(candidate) {
  await send("connect", { connection: candidate });
  connected = true; showSettings(false);
  await load();
}
$("settings-form").addEventListener("submit", async (event) => {
  event.preventDefault(); if (connecting) return;
  connecting = true; connected = false; controls();
  try {
    const candidate = { server: origin($("server").value.trim()), token: $("token").value.trim() };
    if (!candidate.token) throw new Error("Enter a dedicated API key from Pocketmark → API keys.");
    status("Approve server access, then reopen this popup if it closes.");
    // Both operations start within the user gesture. Permission prompts can
    // destroy popups, so store the draft before Chrome presents its dialog.
    const persisted = chrome.storage.local.set({ pendingConnection: candidate });
    const permission = chrome.permissions.request({ origins: [candidate.server + "/*"] });
    const [, granted] = await Promise.all([persisted, permission]);
    if (!granted) { await chrome.storage.local.set({ pendingConnection: null }); throw new Error("Server access was not granted. Click Connect to retry."); }
    await finishConnection(candidate);
    failedCaptures = 0;
    void countFailed();
  } catch (error) { showSettings(true); status(error.message, true); }
  finally { connecting = false; controls(); }
});
$("connection-toggle").addEventListener("click", () => {
  showSettings(!settingsOpen);
  status("");
  if (settingsOpen) $("server").focus();
});
for (const mode of Object.keys(formats)) $("capture-" + mode).addEventListener("change", captureHint);
$("add-tag").addEventListener("click", () => { addTags(); $("tag-input").focus(); });
$("tag-input").addEventListener("keydown", (event) => {
  if (event.key === "Enter" || event.key === ",") { event.preventDefault(); addTags(); }
  if (event.key === "Backspace" && !$("tag-input").value && tags.length) $("selected-tags").lastElementChild?.querySelector("button")?.focus();
});
$("tag-input").addEventListener("input", () => {
  clearTimeout(tagTimer); const sequence = ++tagQuery;
  tagOptions([]);
  $("tag-hint").textContent = "Press Enter or use commas to add tags.";
  tagTimer = setTimeout(async () => {
    try { const data = await send("tags", { query: $("tag-input").value }); if (sequence === tagQuery) tagOptions(data.tags); }
    catch { if (sequence === tagQuery) $("tag-hint").textContent = "Suggestions unavailable. Type a tag and press Enter to add it."; }
  }, 200);
});
function collectionEditor(open) {
  collectionSession++;
  $("collection-name").disabled = !open;
  collectionNameLimit.update();
  $("collection-create").hidden = !open; $("new-collection").setAttribute("aria-expanded", String(open));
  if (open) { $("create-collection").disabled = false; $("create-collection").textContent = "Create collection"; $("collection-name").readOnly = false; $("collection-parent").disabled = false; $("collection-parent").value = $("collection").value; $("collection-name").focus(); }
  globalThis.PocketmarkSelectors?.sync();
}
$("new-collection").addEventListener("click", () => collectionEditor($("collection-create").hidden));
$("cancel-collection").addEventListener("click", () => { collectionEditor(false); $("new-collection").focus(); });
$("collection-name").addEventListener("keydown", (event) => {
  if (event.key === "Enter") { event.preventDefault(); $("create-collection").click(); }
  if (event.key === "Escape") { event.preventDefault(); collectionEditor(false); $("new-collection").focus(); }
});
$("create-collection").addEventListener("click", async () => {
  if (!collectionNameLimit.update().valid) { $("collection-name").reportValidity(); return; }
  const session = collectionSession;
  $("create-collection").disabled = true;
  $("create-collection").textContent = "Creating collection…";
  $("collection-name").readOnly = true; $("collection-parent").disabled = true;
  globalThis.PocketmarkSelectors?.sync();
  try {
    const collection = await send("collection", { name: $("collection-name").value, parentId: Number($("collection-parent").value) || null });
    collections.push(collection);
    if (session === collectionSession) {
      renderCollections(collection.id); collectionEditor(false); $("collection-name").value = "";
      (globalThis.PocketmarkSelectors?.trigger("collection") || $("collection")).focus(); status("Collection created and selected.");
    } else {
      const parent = $("collection-parent").value;
      renderCollections($("collection").value); $("collection-parent").value = parent; globalThis.PocketmarkSelectors?.sync();
      status($("collection-create").hidden ? "Collection created." : "Collection created. Your current draft is unchanged.");
    }
  } catch (error) { status(error.message, true); }
  finally { if (session === collectionSession) { $("create-collection").disabled = false; $("create-collection").textContent = "Create collection"; $("collection-name").readOnly = false; $("collection-parent").disabled = false; globalThis.PocketmarkSelectors?.sync(); } }
});
$("save-form").addEventListener("submit", async (event) => {
  event.preventDefault(); $("save").disabled = true;
  try {
    addTags();
    const fields = { url: activeTab.url, title: $("title").value.trim(), collectionId: Number($("collection").value) || null, tags };
    validate(fields);
    const modes = Object.keys(formats).filter((mode) => $("capture-" + mode).checked);
    status("");
    await submitTask("save", { fields, modes }, fields.url);
    for (const mode of Object.keys(formats)) $("capture-" + mode).checked = false;
  } catch (error) { status(error.message, true); }
  finally { $("save").disabled = false; controls(); }
});
$("retry").addEventListener("click", async () => {
  $("retry").disabled = true;
  try { await submitTask("retry", {}, task.fields.url); }
  finally { $("retry").disabled = false; }
});
$("discard").addEventListener("click", async () => {
  try { await send("discard"); PocketmarkSaveToast.dismiss(); renderTask(null); status("Pending local files discarded. Saved bookmarks and captures are unchanged."); }
  catch (error) { status(error.message, true); }
});
async function initialize() {
  try {
    await chrome.storage.local.setAccessLevel({ accessLevel: "TRUSTED_CONTEXTS" });
    [activeTab] = await chrome.tabs.query({ active: true, currentWindow: true });
    $("page-title").textContent = activeTab?.url && /^https?:\/\//i.test(activeTab.url) ? new URL(activeTab.url).hostname : "Your current page";
    $("page-title").title = activeTab?.url || "";
    await refresh();
    if (task?.status === "running" && task.tabId === activeTab?.id) watchedJobId = task.id;
    const stored = await chrome.storage.local.get(["server", "token", "pendingConnection"]), candidate = stored.pendingConnection || stored;
    $("server").value = candidate.server || ""; $("token").value = candidate.token || "";
    if (stored.pendingConnection) {
      if (await chrome.permissions.contains({ origins: [origin(candidate.server) + "/*"] })) await finishConnection(candidate);
      else { await chrome.storage.local.set({ pendingConnection: null }); throw new Error("Server access was not granted. Click Connect to retry."); }
    } else if (stored.server && stored.token) { connected = true; await load(); }
    else { showSettings(true); status(""); }
  } catch (error) {
    const recoveringTask = connected && (task?.status === "running" || task?.status === "paused");
    showSettings(!recoveringTask);
    status(error.message, true);
  } finally {
    ready = true;
    controls();
    if (connected) void countFailed();
    poll = setInterval(() => { refresh().then(refreshRecapture).catch((error) => status(error.message, true)); }, 1000);
  }
}
window.addEventListener("pagehide", () => { clearInterval(poll); clearTimeout(tagTimer); });
void initialize();
