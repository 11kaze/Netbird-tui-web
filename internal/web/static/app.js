"use strict";
const $ = id => document.getElementById(id);
let token = "", state = null, jobs = [], busy = false, offline = false, dialogSubmit = null;
let dismissed = 0, pendingToggle = null;

// --- helpers ---------------------------------------------------------------

// h builds an element; text always goes in as text nodes, never as HTML.
function h(tag, props, ...kids) {
  const el = document.createElement(tag);
  for (const [k, v] of Object.entries(props || {})) {
    if (v === undefined || v === false) continue;
    if (k.startsWith("on")) el.addEventListener(k.slice(2), v);
    else el.setAttribute(k, v === true ? "" : v);
  }
  el.append(...kids.flat().filter(x => x !== null && x !== undefined && x !== false));
  return el;
}

// fill replaces a container's children only when `key` changed, and keeps
// keyboard focus on the matching control (by data-k).
const keys = {};
function fill(id, key, make) {
  key = JSON.stringify(key);
  if (keys[id] === key) return;
  keys[id] = key;
  const box = $(id);
  const k = box.contains(document.activeElement) && document.activeElement.dataset.k;
  box.replaceChildren(...make());
  if (k) [...box.querySelectorAll("[data-k]")].find(e => e.dataset.k === k)?.focus();
}

function bytes(n) {
  if (!n) return "0 B";
  const i = Math.min(5, Math.floor(Math.log2(n) / 10));
  return (n / 1024 ** i).toFixed(i ? 1 : 0) + " " + ["B", "KB", "MB", "GB", "TB", "PB"][i];
}
const latency = ns => !ns ? "–" : ns < 1e6 ? "<1 ms" : Math.round(ns / 1e6) + " ms";
function ago(t) {
  const d = new Date(t);
  if (!t || d.getFullYear() < 1971) return "–";
  const s = Math.max(0, (Date.now() - d) / 1000);
  if (s < 60) return "just now";
  if (s < 3600) return Math.floor(s / 60) + " min ago";
  if (s < 86400) return Math.floor(s / 3600) + " h ago";
  return Math.floor(s / 86400) + " d ago";
}
const bareIP = ip => (ip || "").split("/")[0];

let toastTimer;
function toast(msg) {
  $("toast").textContent = msg;
  $("toast").hidden = false;
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => { $("toast").hidden = true; }, 4000);
}
async function copy(text) {
  try { await navigator.clipboard.writeText(text); toast("Copied " + text); }
  catch { toast("Could not copy. The address is " + text); }
}

// --- API -------------------------------------------------------------------

async function api(path, body) {
  const res = await fetch("/api/" + path, {
    method: body ? "POST" : "GET",
    headers: { "X-Nbtui-Token": token, "Content-Type": "application/json" },
    body: body && JSON.stringify(body),
  });
  const data = await res.json();
  if (res.status === 401) gate(data.error);
  if (!res.ok) throw new Error(data.error);
  return data;
}

function gate(msg) {
  sessionStorage.removeItem("token");
  token = "";
  $("app").hidden = true;
  $("gate").hidden = false;
  $("gate-msg").textContent = msg;
}

let loading = false;
async function refresh() {
  if (!token || loading) return;
  loading = true;
  try { state = await api("state"); offline = false; }
  catch { offline = true; }
  loading = false;
  render();
}

async function watchJobs() {
  const was = busy;
  try { jobs = await api("jobs"); }
  catch { offline = true; busy = false; render(); return; }
  busy = jobs.some(j => j.running);
  if (busy) setTimeout(watchJobs, 600);
  else if (was) {
    const last = jobs[jobs.length - 1];
    if (!last.error) toast(last.title + ": done");
    while (loading) await new Promise(r => setTimeout(r, 50)); // skip pre-command data
    await refresh();
    pendingToggle = null;
  }
  render();
}

async function act(body) {
  await api("action", body);
  if (body.action === "sudo" || body.action === "url-remove") return refresh();
  busy = true;
  $("toast").hidden = true;
  dismissed = 0;
  render();
  watchJobs();
}
const run = body => act(body).catch(e => { pendingToggle = null; toast(e.message); render(); });

// --- dialogs ---------------------------------------------------------------

function ask(title, ok, body, submit) {
  $("dlg-title").textContent = title;
  $("dlg-ok").textContent = ok;
  $("dlg-err").textContent = "";
  $("dlg-body").replaceChildren(...body);
  dialogSubmit = submit;
  $("dlg").showModal();
}
function field(id, label, props, hint) {
  return h("label", { class: "field" }, label, h("input", { id, type: "text", autocomplete: "off", spellcheck: "false", ...props }), hint && h("small", {}, hint));
}
const activeProfile = () => state?.profiles.find(p => p.active)?.name || state?.status?.profileName || "";

function signIn() {
  const urls = state?.urls || [], profile = activeProfile();
  ask("Sign in to a server", "Sign in and connect", [
    h("p", { class: "muted" }, "Uses the current profile" + (profile ? ", " + profile : "") + "."),
    field("f-url", "Server", { list: "f-urls", required: true, placeholder: "https://api.netbird.io:443", value: state?.status?.management.url || urls[0] || "" }),
    h("datalist", { id: "f-urls" }, urls.map(u => h("option", { value: u }))),
    field("f-key", "Setup key (optional)", { type: "password" }, "Leave empty to sign in through your browser."),
  ], () => act({ action: "login", url: $("f-url").value, setupKey: $("f-key").value, profile }));
}

// The tunnel can be up while the management server is unreachable, so go by the
// daemon's own state rather than the management link.
const isUp = s => s?.daemonStatus === "Connected" || !!s?.management.connected;

// --- rendering -------------------------------------------------------------

function render() {
  if (!token) return;
  $("app").hidden = false;
  const s = state?.status, on = isUp(s), degraded = on && !s.management.connected;
  const running = jobs.find(j => j.running);

  $("conn").dataset.state = busy || degraded ? "busy" : !state ? "loading" : on ? "on" : "off";
  $("conn-state").textContent = busy ? (running?.title || "Working") + "…"
    : !state ? "Loading" : !s ? "Service unreachable" : degraded ? "Connected, server unreachable" : on ? "Connected"
    : s.daemonStatus === "NeedsLogin" ? "Sign-in needed" : "Disconnected";
  $("ip").textContent = bareIP(s?.netbirdIp) || "No address";
  $("ip").disabled = !s?.netbirdIp;
  $("fqdn").textContent = s?.fqdn || "";
  $("toggle").textContent = on ? "Disconnect" : "Connect";
  $("toggle").classList.toggle("quiet", on);
  $("toggle").disabled = busy || offline || !s;
  $("signin").disabled = busy || offline || !s;
  $("add-profile").disabled = busy || offline;
  $("sudo").checked = !!state?.sudo;
  $("sudo-box").hidden = !!state?.root;
  document.title = (on ? "Connected" : "Disconnected") + " – NetBird";

  renderBanner(running);
  if (!state) return;
  renderDevice(s);
  renderPath(s, on);
  renderPeers(s);
  renderNetworks();
  renderProfiles();
  renderActivity(s);
}

function renderBanner(running) {
  const last = jobs[jobs.length - 1];
  let kind = "", msg = "", buttons = [];
  if (offline) {
    kind = "bad"; msg = "Lost contact with nbtui. Check that it is still running in your terminal.";
  } else if (running?.loginUrl && /^https?:\/\//.test(running.loginUrl)) {
    msg = "Finish signing in through your browser. This page updates when you are done.";
    buttons = [h("a", { class: "btn primary", href: running.loginUrl, target: "_blank", rel: "noopener noreferrer", "data-k": "login" }, "Open sign-in page"), cancelBtn()];
  } else if (running) {
    if (Date.now() - new Date(running.started) > 4000) {
      msg = running.title + " is still running." + (state?.sudo ? " Check the terminal for a sudo password prompt." : "");
      buttons = [cancelBtn()];
    }
  } else if (last?.error && last.id !== dismissed) {
    kind = "bad";
    const lines = last.output.trim().split("\n").filter(Boolean);
    const why = last.error.startsWith("exit status") && lines.length ? lines[lines.length - 1] : last.error;
    msg = last.title + " failed: " + why;
    if (/permission|privilege|root/i.test(why) && !state?.sudo && !state?.root) msg += ". Try turning on “Make changes with sudo”.";
    buttons = [h("button", { class: "btn", "data-k": "dismiss", onclick: () => { dismissed = last.id; render(); } }, "Dismiss")];
  } else if (state?.statusError) {
    kind = "bad"; msg = "Cannot reach the NetBird service. Check it with “netbird service status”. " + state.statusError;
  }
  $("banner").hidden = !msg;
  $("banner").className = "banner " + kind;
  fill("banner", [msg, buttons.length], () => [h("div", {}, msg), ...buttons]);
}
const cancelBtn = () => h("button", { class: "btn", "data-k": "cancel", onclick: () => api("cancel", {}).catch(e => toast(e.message)) }, "Cancel");

function renderDevice(s) {
  const rows = [["Profile", activeProfile() || "–"]];
  if (s) rows.push(
    ["IPv6", bareIP(s.netbirdIpv6) || "–"],
    ["Interface", s.usesKernelInterface ? "Kernel" : "Userspace"],
    ["WireGuard port", s.wireguardPort || "–"],
    ["Quantum-safe", s.quantumResistance ? "On" : "Off"],
    ["NetBird", s.daemonVersion || "–"]);
  fill("device", rows, () => rows.flatMap(([k, v]) => [h("dt", {}, k), h("dd", {}, String(v))]));
}

function host(u) { try { return new URL(u).host; } catch { return u || ""; } }

function renderPath(s, on) {
  const srv = c => !s ? ["idle", "Unknown"] : c.connected ? ["ok", host(c.url)] : ["bad", c.error || "Not connected"];
  const r = s?.relays, p = s?.peers;
  const steps = [
    ["This device", s ? "ok" : "bad", s ? "Service running" : "Service unreachable"],
    ["Management", ...srv(s?.management)],
    ["Signal", ...srv(s?.signal)],
    ["Relays", !on ? "idle" : r.available === r.total ? "ok" : r.available ? "warn" : "bad", r ? `${r.available} of ${r.total} available` : "Unknown"],
    ["Peers", on && p.connected ? "ok" : "idle", p ? `${p.connected} of ${p.total} connected` : "Unknown"],
  ];
  fill("path", steps, () => steps.map(([n, c, d]) => h("li", { class: c }, h("i", { class: "node" }), h("b", {}, n), h("span", {}, d))));
}

function empty(id, msg) { $(id).textContent = msg; $(id).hidden = !msg; }

const rank = { Connected: 0, Connecting: 1 };
const tone = { Connected: "ok", Connecting: "warn" };
function renderPeers(s) {
  const all = s?.peers.details || [], q = $("peer-q").value.trim().toLowerCase(), only = $("peer-on").checked;
  const list = all
    .filter(p => (!only || p.status === "Connected") && (!q || (p.fqdn + " " + p.netbirdIp).toLowerCase().includes(q)))
    .sort((a, b) => (rank[a.status] ?? 2) - (rank[b.status] ?? 2) || a.fqdn.localeCompare(b.fqdn));
  $("n-peers").textContent = all.length || "";
  const rows = list.map(p => [p.fqdn, p.netbirdIp, p.status,
    p.status !== "Connected" ? "–" : p.relayed || p.connectionType === "Relayed" ? "Relayed" : "Direct",
    latency(p.latency), bytes(p.transferReceived), bytes(p.transferSent), ago(p.lastWireguardHandshake)]);
  fill("peers", rows, () => rows.map(([fqdn, ip, st, route, lat, rx, tx, seen]) =>
    h("tr", { class: st === "Connected" ? "" : "off" },
      h("td", { title: fqdn }, fqdn.split(".")[0] || "–"),
      h("td", {}, h("button", { class: "copy mono", title: "Copy IP address", "data-k": ip, onclick: () => copy(ip) }, ip)),
      h("td", {}, h("span", { class: "state " + (tone[st] || "") }, h("i", { class: "dot" }), st)),
      h("td", {}, route), h("td", { class: "num" }, lat), h("td", { class: "num" }, rx),
      h("td", { class: "num" }, tx), h("td", { class: "num" }, seen))));
  $("peers").closest(".scroll").hidden = !rows.length;
  empty("peers-empty", rows.length ? "" : all.length ? "No peers match this filter." : "No peers yet. They appear here once you connect.");
}

function renderNetworks() {
  const all = state.networks, q = $("net-q").value.trim().toLowerCase();
  const list = all.filter(n => !q || (n.id + " " + n.network).toLowerCase().includes(q))
    .map(n => ({ ...n, selected: pendingToggle?.id === n.id ? pendingToggle.on : n.selected }));
  $("n-networks").textContent = all.length || "";
  fill("networks", [list, busy], () => list.map(n => h("li", {},
    h("div", { class: "grow" }, h("div", {}, n.id), h("div", { class: "muted mono" }, n.network)),
    h("button", { class: "switch", role: "switch", "aria-checked": String(n.selected), "aria-label": "Use network " + n.id,
      "data-k": n.id, disabled: busy, onclick: () => { pendingToggle = { id: n.id, on: !n.selected }; run({ action: "network", name: n.id, on: !n.selected }); } }))));
  empty("networks-empty", list.length ? "" : all.length ? "No networks match this filter."
    : state.networksError ? "Could not load networks: " + state.networksError : "No routed networks are shared with this device.");
}

function renderProfiles() {
  const list = state.profiles;
  $("n-profiles").textContent = list.length || "";
  fill("profiles", [list, busy], () => list.map(p => h("li", {},
    h("div", { class: "grow" }, p.name),
    p.active ? h("span", { class: "tag" }, "Active")
      : h("button", { class: "btn", "data-k": "use " + p.name, disabled: busy, onclick: () => switchTo(p.name) }, "Switch"),
    h("button", { class: "btn", "data-k": "ren " + p.name, disabled: busy, "aria-label": "Rename " + p.name, onclick: () => rename(p.name) }, "Rename"),
    !p.active && h("button", { class: "btn", "data-k": "rm " + p.name, disabled: busy, "aria-label": "Remove " + p.name, onclick: () => remove(p.name) }, "Remove"))));
  empty("profiles-empty", list.length ? "" : state.profilesError ? "Could not load profiles: " + state.profilesError : "No profiles.");
}

const switchTo = name => ask(`Switch to ${name}?`, "Switch profile",
  [h("p", {}, "This can interrupt your current connection. If you are disconnected afterwards, press Connect.")],
  () => act({ action: "profile-select", name }));
const rename = name => ask(`Rename ${name}`, "Rename", [field("f-name", "New name", { required: true, value: name })],
  () => act({ action: "profile-rename", name, newName: $("f-name").value }));
const remove = name => ask(`Remove ${name}?`, "Remove profile",
  [h("p", {}, "Its saved server and login are deleted from this device.")],
  () => act({ action: "profile-remove", name }));

function renderActivity(s) {
  const list = [...jobs].reverse();
  fill("jobs", list, () => {
    if (!list.length) return [h("p", { class: "muted" }, "Nothing yet. Commands you run here are listed with their output.")];
    const open = new Set([...$("jobs").querySelectorAll("details[open]")].map(d => d.dataset.id));
    return list.map(j => h("details", { "data-id": j.id, open: open.has(String(j.id)) },
      h("summary", { "data-k": "job" + j.id }, new Date(j.started).toLocaleTimeString() + "  " + j.title + " ",
        h("span", { class: j.error ? "err" : "muted" }, j.running ? "running" : j.error ? "failed" : "done")),
      h("pre", {}, [j.output.trim(), j.error].filter(Boolean).join("\n") || "No output")));
  });
  const ev = [...(s?.events || [])].reverse();
  fill("events", ev, () => ev.length ? ev.map(e => {
    const sev = (e.severity || "").toUpperCase();
    const more = [e.metadata?.id, e.metadata?.network].filter(Boolean).join(", ");
    return h("li", { class: /ERROR|CRITICAL/.test(sev) ? "bad" : sev === "WARNING" ? "warn" : "" },
      h("i", { class: "dot", title: sev.toLowerCase() }),
      h("div", { class: "grow" }, h("div", {}, e.userMessage || e.message), more && h("div", { class: "muted small" }, more)),
      h("time", { datetime: e.timestamp }, new Date(e.timestamp).toLocaleString([], { dateStyle: "medium", timeStyle: "short" })));
  }) : [h("li", { class: "muted" }, "No recent events.")]);
}

// --- wiring ----------------------------------------------------------------

const tabs = ["peers", "networks", "profiles", "activity"];
function show(name) {
  for (const t of tabs) {
    $("tab-" + t).setAttribute("aria-selected", String(t === name));
    $("tab-" + t).tabIndex = t === name ? 0 : -1;
    $("view-" + t).hidden = t !== name;
  }
}
tabs.forEach((t, i) => {
  $("tab-" + t).addEventListener("click", () => show(t));
  $("tab-" + t).addEventListener("keydown", e => {
    const d = { ArrowRight: 1, ArrowLeft: -1 }[e.key];
    if (!d) return;
    const next = tabs[(i + d + tabs.length) % tabs.length];
    show(next);
    $("tab-" + next).focus();
  });
});

$("toggle").addEventListener("click", () => {
  if (!isUp(state?.status)) return run({ action: "up" });
  ask("Disconnect from NetBird?", "Disconnect", [h("p", {}, "You will lose access to peers and networks until you reconnect.")],
    () => act({ action: "down" }));
});
$("signin").addEventListener("click", signIn);
$("add-profile").addEventListener("click", () => ask("Add profile", "Add profile",
  [field("f-name", "Name", { required: true })], () => act({ action: "profile-add", name: $("f-name").value })));
$("ip").addEventListener("click", () => copy(bareIP(state.status.netbirdIp)));
$("sudo").addEventListener("change", e => run({ action: "sudo", on: e.target.checked }));
$("peer-q").addEventListener("input", () => state && renderPeers(state.status));
$("peer-on").addEventListener("change", () => state && renderPeers(state.status));
$("net-q").addEventListener("input", () => state && renderNetworks());
$("dlg-cancel").addEventListener("click", () => $("dlg").close());
$("dlg").addEventListener("close", () => $("dlg-body").replaceChildren()); // drops any typed setup key
$("dlg-form").addEventListener("submit", async e => {
  e.preventDefault();
  $("dlg-ok").disabled = true;
  try { await dialogSubmit(); $("dlg").close(); }
  catch (err) { $("dlg-err").textContent = err.message; }
  $("dlg-ok").disabled = false;
});

async function start() {
  const hash = new URLSearchParams(location.hash.slice(1));
  history.replaceState(null, "", location.pathname);
  try {
    if (hash.has("token")) token = hash.get("token");
    else if (hash.has("code")) token = (await api("session", { code: hash.get("code") })).token;
    else token = sessionStorage.getItem("token") || "";
  } catch { return; } // api() already explained why
  if (!token) return gate("Open the link printed in the terminal by nbtui --web.");
  sessionStorage.setItem("token", token);
  $("gate").hidden = true;
  show("peers");
  render();
  await Promise.all([refresh(), watchJobs()]);
  setInterval(() => { if (!document.hidden) refresh(); }, 4000);
  document.addEventListener("visibilitychange", () => { if (!document.hidden) refresh(); });
}
start();
