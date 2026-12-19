"use strict";
importScripts("name-limit.js", "common.js", "job-store.js", "capture.js", "save-toast.js");
const { formats, websites, origin, request, json, validate, validateURL } = Pocketmark;
const blobKeys = Object.keys(formats);
let busy = false;
const initialized = chrome.storage.local.setAccessLevel({ accessLevel: "TRUSTED_CONTEXTS" });
const badgeChecks = new Map();
const toastPorts = new Set();
let toastTheme;

// Each visible toast subscribes only for its short lifetime. The injected
// script receives the palette name and has no access to connection storage.
chrome.runtime.onConnect.addListener((port) => {
  if (port.name !== "save-toast-theme" || port.sender?.id !== chrome.runtime.id) return;
  toastPorts.add(port);
  port.onDisconnect.addListener(() => toastPorts.delete(port));
  if (toastTheme) port.postMessage(toastTheme);
});

function updateToastTheme(value) {
  toastTheme = value === "light" ? "light" : "dark";
  for (const port of toastPorts) {
    try { port.postMessage(toastTheme); } catch { toastPorts.delete(port); }
  }
}

async function connection(server) {
  const value = await chrome.storage.local.get(["server", "token"]);
  if (!value.server || !value.token) throw new Error("Connect to Pocketmark with a dedicated API key first.");
  value.server = origin(value.server);
  if (server && value.server !== server) throw new Error("Reconnect to the task's original server before retrying.");
  if (!await chrome.permissions.contains({ origins: [value.server + "/*"] })) throw new Error("Server access was revoked. Reconnect in Connection settings.");
  return value;
}

async function findBookmark(conn, url) {
  const { links } = await request(conn, `/api/links?url=${encodeURIComponent(url)}`);
  return links.find((link) => link.url === url) || null;
}

function setTabBadge(tabId, saved) {
  const changes = [
    chrome.action.setBadgeText({ tabId, text: saved ? "✓" : "" }),
    chrome.action.setTitle({ tabId, title: saved ? "Saved to Pocketmark" : "Save to Pocketmark" }),
  ];
  if (saved) changes.push(chrome.action.setBadgeBackgroundColor({ tabId, color: "#0a6d60" }));
  return Promise.all(changes);
}

async function refreshBadge(tabId, savedJob) {
  // Only the latest check may paint this tab. Keep no browsing history.
  const check = Symbol();
  badgeChecks.set(tabId, check);
  try {
    await setTabBadge(tabId, false);
    const tab = await chrome.tabs.get(tabId);
    if (!tab.active || tab.incognito) return;
    validateURL(tab.url);
    await initialized;
    const conn = await connection();
    if (badgeChecks.get(tabId) !== check) return;
    const saved = (savedJob?.server === conn.server && savedJob.fields.url === tab.url) ||
      await findBookmark(conn, tab.url);
    if (saved && badgeChecks.get(tabId) === check) await setTabBadge(tabId, true);
  } catch {
    // A closed/private/unsupported tab or an unavailable server has no check.
  } finally {
    if (badgeChecks.get(tabId) === check) badgeChecks.delete(tabId);
  }
}

async function refreshActiveBadges(windowId) {
  const query = { active: true };
  if (Number.isInteger(windowId)) query.windowId = windowId;
  else badgeChecks.clear();
  // A window can close between the focus event and the query.
  const tabs = await chrome.tabs.query(query).catch(() => []);
  await Promise.all(tabs.map((tab) => refreshBadge(tab.id)));
}

chrome.tabs.onActivated.addListener(({ tabId }) => refreshBadge(tabId));
chrome.tabs.onUpdated.addListener((tabId, change, tab) => {
  if (tab.active && (change.url || change.status === "loading")) return refreshBadge(tabId);
});
chrome.windows.onFocusChanged.addListener((windowId) => {
  if (windowId !== chrome.windows.WINDOW_ID_NONE) return refreshActiveBadges(windowId);
});
chrome.runtime.onStartup.addListener(refreshActiveBadges);
chrome.runtime.onInstalled.addListener(refreshActiveBadges);
chrome.permissions.onRemoved.addListener(refreshActiveBadges);
chrome.storage.onChanged.addListener((changes, area) => {
  if (area === "local" && (changes.server || changes.token)) return refreshActiveBadges();
});

async function state() {
  const job = await jobStore.read("job");
  if (job?.status === "running" && !busy) {
    // A worker/browser restart never silently resumes network work or recaptures
    // a changed page. Persist the interruption for the next manual action.
    job.status = "paused";
    job.message = "Interrupted. Retry saved files; missing captures need the original page open.";
    for (const item of job.items) if (item.status === "capturing" || item.status === "uploading") item.status = "failed";
    await jobStore.write({ job });
  }
  return job || null;
}

async function saveBookmark(job, conn) {
  const update = (link) => request(conn, `/api/links/${link.id}`, json("PUT", {
    url: link.url, title: job.fields.title, collectionId: job.fields.collectionId, tags: job.fields.tags,
    description: link.description, notes: link.notes, favorite: link.favorite, read: link.read,
  }));
  let link = await findBookmark(conn, job.fields.url);
  if (link) return update(link);
  try { return await request(conn, "/api/links", json("POST", job.fields)); }
  catch (error) {
    // The website or another browser may have created this URL in the meantime,
    // or the create response may have been lost. Reconcile before retrying.
    link = await findBookmark(conn, job.fields.url);
    if (link) return update(link);
    throw error;
  }
}

// The server refuses work while its one archive slot, rate limit or database is
// used up. Nothing was saved then, so sending the same request again is safe.
async function retryBusy(work) {
  for (let attempt = 1; ; attempt++) {
    try { return await work(); }
    catch (error) {
      if (attempt === 5 || ![409, 429, 503].includes(error.status)) throw error;
      await pause(3000);
    }
  }
}

const uploadCapture = (conn, id, name, blob) => retryBusy(() =>
  request(conn, `/api/links/${id}/assets?name=${encodeURIComponent(name)}`, { method: "POST", headers: { "Content-Type": blob.type }, body: blob }));

async function sourceTab(job) {
  const tab = await chrome.tabs.get(job.tabId);
  if (tab.url !== job.fields.url) throw new Error("Open the original page and retry the missing captures.");
  return tab;
}

async function run(job) {
  let target;
  try {
    const conn = await connection(job.server);
    // An attached debugger keeps MV3 workers alive on Chrome 118+. Retain it
    // through uploads as well, then always detach. No permanent keepalive loop.
    const missing = [];
    for (const item of job.items) if (item.status !== "saved" && !await jobStore.read(item.mode)) missing.push(item);
    if (missing.length) {
      try {
        const tab = await sourceTab(job);
        target = { tabId: tab.id };
        await chrome.debugger.attach(target, "1.3");
        for (const item of missing) {
          try {
            item.status = "capturing"; item.error = "";
            job.message = `Capturing ${formats[item.mode][0].toLowerCase()}…`;
            await jobStore.write({ job });
            const blob = await captureFormat(item.mode, tab);
            item.size = blob.size; item.status = "ready";
            await jobStore.write({ job, [item.mode]: blob });
          } catch (error) {
            item.status = "failed"; item.error = error.message;
            await jobStore.write({ job });
          }
        }
      } catch (error) {
        for (const item of missing) if (item.status !== "ready") { item.status = "failed"; item.error = error.message; }
        await jobStore.write({ job });
      }
    }
    job.message = "Saving bookmark…";
    await jobStore.write({ job });
    // Save even if every capture failed. Once committed, retries only resend
    // captures and never overwrite subsequent library edits.
    if (!job.linkId) {
      const link = await saveBookmark(job, conn);
      job.linkId = link.id;
      await jobStore.write({ job });
      void refreshBadge(job.tabId, job);
    }
    for (const item of job.items) {
      if (item.status === "saved") continue;
      const blob = await jobStore.read(item.mode);
      if (!blob) continue;
      try {
        item.status = "uploading"; item.error = "";
        job.message = `Uploading ${formats[item.mode][0].toLowerCase()}…`;
        await jobStore.write({ job });
        // Stable, per-job filenames let manual retries reconcile a successful
        // upload whose response was lost without creating another attachment.
        const assets = await request(conn, `/api/links/${job.linkId}/assets`);
        const existing = assets.find((asset) => asset.name === item.name && asset.size === blob.size);
        if (!existing) await uploadCapture(conn, job.linkId, item.name, blob);
        item.status = "saved";
        await jobStore.write({ job }, [item.mode]);
      } catch (error) {
        item.status = "failed"; item.error = error.message;
        await jobStore.write({ job });
      }
    }
    job.status = job.items.every((item) => item.status === "saved") ? "done" : "paused";
    job.message = job.status === "done" ? "Saved to Pocketmark." : "Bookmark saved. Some captures need attention; retry or discard them.";
  } catch (error) {
    job.status = "paused";
    job.message = `${job.linkId ? "Bookmark saved. " : "Bookmark not confirmed. "}${error.message} Retry manually.`;
  } finally {
    if (target) { try { await chrome.debugger.detach(target); } catch {} }
    try {
      await PocketmarkSaveToast.showInTab(job.tabId, job.fields.url, PocketmarkSaveToast.outcome(job), toastTheme);
      await jobStore.write({ job }, job.status === "done" ? blobKeys : []);
    } finally { busy = false; }
  }
}

// Recapture of bookmarks the server could not fetch. Pages open one at a time in
// a separate window, with this browser's sessions. It never touches the save
// task above, so the owner can keep saving pages meanwhile.
let recapture, recapturing = false;
const pause = (ms) => new Promise((resolve) => setTimeout(resolve, ms));
const storeRecapture = () => jobStore.write({ recapture });

async function recaptureState() {
  recapture ??= await jobStore.read("recapture");
  if (recapture?.status === "running" && !recapturing) {
    recapture.status = "stopped";
    recapture.message = "Chrome interrupted the recapture.";
    for (const id of recapture.tabs.splice(0)) await chrome.tabs.remove(id).catch(() => {});
    await storeRecapture();
  }
  const { server } = await chrome.storage.local.get(["server"]);
  return recapture?.server === server ? recapture : null;
}

// Tab ids start over with each browser session and could name unrelated tabs.
chrome.runtime.onStartup.addListener(async () => {
  recapture ??= await jobStore.read("recapture");
  if (!recapture || recapturing) return;
  recapture.tabs = [];
  for (const problem of recapture.problems) delete problem.tabId;
  await storeRecapture();
});

async function failedBookmarks(conn) {
  const failed = [];
  for (let page = 1; ; page++) {
    const { links, total } = await retryBusy(() => request(conn, `/api/links?status=failed&sort=oldest&pageSize=200&page=${page}`));
    // A server without the status filter returns the whole library.
    failed.push(...links.filter((link) => link.status === "failed"));
    if (!links.length || page * 200 >= total) return failed;
  }
}

// Serialized into the page, so it only uses the page's own globals.
function inspectPage() {
  return {
    url: location.href,
    status: performance.getEntriesByType("navigation")[0]?.responseStatus || 0,
    password: [...document.querySelectorAll('input[type="password"]')].some((input) => input.getClientRects().length),
    text: document.body?.innerText.trim().length || 0,
  };
}

// Saving marks a bookmark as captured, so refuse pages that are probably not
// the article. The owner can still open one and capture it deliberately.
function pageProblem(page, url) {
  if (!page) return "The page could not be opened.";
  const from = new URL(url), to = new URL(page.url), host = (value) => value.hostname.replace(/^www\./, "");
  if (page.status >= 400) return `The website answered with HTTP ${page.status}.`;
  if (host(from) !== host(to)) return `The website redirected to ${to.hostname}.`;
  if (from.pathname !== "/" && to.pathname === "/") return "The website redirected to its home page.";
  if (page.password && page.text < 2000) return "The website asks you to sign in.";
  if (page.text < 200) return "The page shows almost no text.";
  return "";
}

// A page dialog such as alert() would otherwise block an injection forever.
async function within(ms, work) {
  let timer;
  try {
    return await Promise.race([work, new Promise((_, reject) => { timer = setTimeout(() => reject(new Error("The page stopped responding.")), ms); })]);
  } finally { clearTimeout(timer); }
}

async function waitForArticle(tabId, url) {
  let problem = "", clean = 0, refused = 0;
  for (let second = 0; second < 30; second++) {
    await pause(1000);
    if (recapture.status !== "running") throw new Error("Recapture stopped.");
    const tab = await chrome.tabs.get(tabId).catch(() => { throw new Error("The tab closed before the page appeared. The link may download a file."); });
    const page = await within(5000, chrome.scripting.executeScript({ target: { tabId }, func: inspectPage, injectImmediately: true }))
      .then(([frame]) => frame?.result, () => null);
    problem = pageProblem(page, url);
    if (tab.status !== "complete") { clean = refused = 0; continue; }
    // Scripts get three seconds to render. Anti-bot checks often reload into the
    // article by themselves, so only missing pages are refused quickly.
    if (!problem) { refused = 0; if (++clean === 3) return; continue; }
    clean = 0;
    if (++refused >= (!page || page.status === 404 || page.status === 410 ? 3 : 12)) break;
  }
  if (problem) throw new Error(problem);
}

async function uploadRecapture(conn, id, tab) {
  // Chrome stops a worker after 30 seconds without an extension API call, and
  // an upload makes none.
  const alive = setInterval(() => { void chrome.runtime.getPlatformInfo(); }, 20000);
  try {
    const blob = await within(60000, captureFormat("html", tab));
    await uploadCapture(conn, id, `html-${crypto.randomUUID()}.html`, blob);
    const link = await retryBusy(() => request(conn, `/api/links/${id}`));
    if (link.status !== "ready") throw Object.assign(new Error("The copy was saved, but Pocketmark could not read its text."), { unreadable: true });
  } finally { clearInterval(alive); }
}

async function runRecapture(links) {
  let blank;
  try {
    const opened = await chrome.windows.create({ url: "about:blank", focused: false });
    blank = opened.tabs[0].id;
    recapture.tabs = [blank];
    for (const link of links) {
      if (recapture.status !== "running") break;
      const conn = await connection(recapture.server);
      recapture.title = link.title || link.url;
      await storeRecapture();
      // Also stops the run when the server or key no longer works, rather than
      // opening every remaining page for nothing.
      const current = await retryBusy(() => request(conn, `/api/links/${link.id}`)).catch((error) => { if (error.status === 404) return null; throw error; });
      if (current?.status === "failed" && current.url === link.url) {
        let tab;
        try {
          validateURL(link.url);
          // A fresh tab per bookmark: a link that downloads a file or never
          // answers cannot be mistaken for the previous article.
          tab = await chrome.tabs.create({ windowId: opened.id, url: link.url });
          recapture.tabs = [blank, tab.id];
          await storeRecapture();
          await waitForArticle(tab.id, link.url);
          await uploadRecapture(conn, link.id, await chrome.tabs.get(tab.id));
          recapture.saved++;
        } catch (error) {
          if (recapture.status !== "running") break;
          await chrome.windows.get(opened.id).catch(() => { throw new Error("The recapture window was closed."); });
          recapture.problems.push({ id: link.id, url: link.url, title: link.title, reason: error.message, unreadable: error.unreadable });
        } finally {
          if (tab) await chrome.tabs.remove(tab.id).catch(() => {});
        }
      }
      recapture.done++;
      await storeRecapture();
    }
    if (recapture.status === "running") recapture.status = "done";
  } catch (error) {
    recapture.status = "stopped";
    recapture.message = error.message;
  } finally {
    // Only close what this run opened; the owner may have added tabs.
    if (blank) await chrome.tabs.remove(blank).catch(() => {});
    recapture.tabs = [];
    recapturing = false;
    await storeRecapture();
  }
}

async function dispatchRecapture(message) {
  if (message.type === "recapture-state") return recaptureState();
  if (message.type === "recapture-count") {
    const failed = await failedBookmarks(await connection()), state = await recaptureState();
    if (state && !recapturing) {
      state.problems = state.problems.filter(({ id }) => failed.some((link) => link.id === id));
      await storeRecapture();
    }
    return failed.length;
  }
  if (message.type === "recapture-start") {
    if (recapturing) throw new Error(recapture?.status === "running" ? "A recapture is already running." : "The last recapture is still stopping. Try again in a moment.");
    recapturing = true;
    try {
      const conn = await connection();
      if (!await chrome.permissions.contains(websites)) throw new Error("Allow access to websites to recapture them.");
      const failed = await failedBookmarks(conn);
      // Their copies are already attached; another run would only add duplicates.
      const problems = ((await recaptureState())?.problems || []).filter((problem) => problem.unreadable && failed.some(({ id }) => id === problem.id));
      const links = failed.filter(({ id }) => !problems.some((problem) => problem.id === id));
      if (!links.length) throw new Error(problems.length ? "Every remaining page already has a saved copy." : "No failed captures are left.");
      recapture = { server: conn.server, status: "running", total: links.length, done: 0, saved: 0, title: "", message: "", problems, tabs: [] };
      await storeRecapture();
      void runRecapture(links).catch(console.error);
      return recapture;
    } catch (error) { recapturing = false; throw error; }
  }
  const state = await recaptureState();
  if (message.type === "recapture-stop") {
    if (state?.status === "running") { state.status = "stopped"; await storeRecapture(); }
    return state;
  }
  const problem = state?.problems.find(({ id }) => id === message.id);
  if (!problem) throw new Error("This bookmark no longer needs a capture.");
  if (message.type === "recapture-open") {
    problem.tabId = (await chrome.tabs.create({ url: problem.url })).id;
    await storeRecapture();
    return state;
  }
  if (message.type !== "recapture-page") throw new Error("Unknown extension command.");
  const tab = await chrome.tabs.get(message.tabId);
  validateURL(tab.url);
  await uploadRecapture(await connection(state.server), problem.id, tab);
  state.problems = state.problems.filter((value) => value !== problem);
  state.saved++;
  await storeRecapture();
  return state;
}

async function dispatch(message) {
  await initialized;
  if (String(message.type).startsWith("recapture-")) return dispatchRecapture(message);
  if (message.type === "theme") return updateToastTheme(message.theme);
  if (message.type === "state") return state();
  if (message.type === "tags") return request(await connection(), `/api/tags/browse?q=${encodeURIComponent(String(message.query || "").slice(0, 512))}`);
  if (message.type === "load") {
    const conn = await connection(), tab = await chrome.tabs.get(message.tabId);
    validateURL(tab.url);
    const [collections, tags, link] = await Promise.all([
      request(conn, "/api/collections"), request(conn, "/api/tags"),
      findBookmark(conn, tab.url),
    ]);
    return { collections, tags, link, server: conn.server };
  }
  // All mutations acquire this lock before the first asynchronous read. Multiple
  // popups cannot race to overwrite the one durable job or its captured files.
  if (busy) throw new Error("A task is running. Wait for it to finish.");
  busy = true;
  let launched = false;
  try {
    const job = await jobStore.read("job");
    if (message.type === "connect") {
      const candidate = { server: origin(message.connection.server), token: message.connection.token };
      if (job && job.status !== "done" && job.server !== candidate.server) throw new Error("Retry or discard the current task before changing servers.");
      if (typeof candidate.token !== "string" || !candidate.token.trim()) throw new Error("Enter a dedicated API key.");
      if (!await chrome.permissions.contains({ origins: [candidate.server + "/*"] })) throw new Error("Server access was not granted. Click Connect to retry.");
      const session = await request(candidate, "/api/session");
      if (session?.authenticated !== true) throw new Error("The server did not confirm an authenticated connection.");
      await chrome.storage.local.set({ ...candidate, pendingConnection: null });
      return { connected: true };
    }
    if (message.type === "collection") {
      const name = String(message.name || "").trim();
      if (!name || new TextEncoder().encode(name).length > 120) throw new Error("Collection name must be 1–120 bytes.");
      return request(await connection(), "/api/collections", json("POST", { name, parentId: message.parentId || null }));
    }
    if (message.type === "discard") {
      await jobStore.write({}, ["job", ...blobKeys]);
      return null;
    }
    if (message.type === "retry") {
      if (!job || job.status === "done") throw new Error("There is no task to retry.");
      await connection(job.server);
      // Reopening the same URL in a new tab can recover failed acquisition;
      // already captured blobs are always reused, even without the source tab.
      if (Number.isInteger(message.tabId)) {
        const tab = await chrome.tabs.get(message.tabId);
        if (tab.url === job.fields.url) job.tabId = tab.id;
      }
      job.status = "running"; job.message = "Retrying…";
      updateToastTheme(message.theme);
      await jobStore.write({ job });
      launched = true;
      void run(job).catch(console.error);
      return job;
    }
    if (message.type !== "save") throw new Error("Unknown extension command.");
    if (job && job.status !== "done") throw new Error("Retry or discard the previous task before saving another page.");
    validate(message.fields);
    const conn = await connection(), tab = await chrome.tabs.get(message.tabId);
    if (tab.url !== message.fields.url) throw new Error("The source page changed. Reopen the extension.");
    if (!Array.isArray(message.modes) || message.modes.length > 4 || message.modes.some((mode) => !Object.hasOwn(formats, mode))) throw new Error("Select valid capture formats.");
    const id = crypto.randomUUID();
    updateToastTheme(message.theme);
    const next = { id, server: conn.server, tabId: tab.id, fields: message.fields, status: "running", message: "Starting…", items: [...new Set(message.modes)].map((mode) => ({ mode, status: "pending", name: `${mode}-${id}.${formats[mode][1]}` })) };
    await jobStore.write({ job: next }, blobKeys);
    launched = true;
    void run(next).catch(console.error);
    return next;
  } finally { if (!launched) busy = false; }
}

chrome.runtime.onMessage.addListener((message, sender, sendResponse) => {
  if (sender.id !== chrome.runtime.id || sender.url !== chrome.runtime.getURL("popup.html")) return false;
  dispatch(message).then((value) => sendResponse({ ok: true, value }), (error) => sendResponse({ ok: false, error: error.message }));
  return true;
});
