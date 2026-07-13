// Portus UI mock API — a zero-dependency stand-in for the Go daemon, for
// developing the frontend without a Pi.
//
// It answers every /api/* route the SPA calls with canned, type-correct JSON
// (the shapes mirror web/src/lib/types.ts). A tiny control panel at
//   http://localhost:8080/__mock
// lets you flip any subsystem to return errors instead of data, and toggle the
// whole-app phases (logged-out, setup-not-done) — all live, no restart.
//
// Run it with:  npm run mock   (from web/, or `make mock` from the repo root)
// Vite proxies /api here on :8080, exactly like the real daemon, so
// `npm run dev` + this = the full UI with hot reload.

import { createServer } from "node:http";

const PORT = Number(process.env.PORT || 8080);

// --- live, mutable dev state (driven by the control panel) ---------------------
// `fail` holds the subsystem groups currently forced to error. `authenticated`
// and `setupComplete` drive the two whole-app gates the SPA branches on.
const state = {
  authenticated: true,
  setupComplete: true,
  fail: {
    network: false,
    devices: false,
    wifi: false,
    hotspot: false,
    tailscale: false,
    sync: false,
    updates: false,
    system: false,
  },
};

const GROUPS = Object.keys(state.fail);

// --- canned data ---------------------------------------------------------------
// Deliberately varied so every UI branch has something to render: an enterprise
// network in the scan, a mounted and an unmounted drive, a succeeded and a
// failed backup, an available app update, etc.

const wifiInterfaces = [
  { name: "wlan0", ap_capable: true },
  { name: "wlan1", ap_capable: true },
];

const scanResults = [
  { ssid: "HomeNet", signal: 92, security: "WPA2", enterprise: false },
  { ssid: "HomeNet-5G", signal: 78, security: "WPA3", enterprise: false },
  { ssid: "Cafe Free WiFi", signal: 55, security: "Open", enterprise: false },
  { ssid: "eduroam", signal: 40, security: "WPA2-Enterprise", enterprise: true },
  { ssid: "Neighbour", signal: 22, security: "WPA2", enterprise: false },
];

const savedConnections = [
  { uuid: "conn-home", name: "HomeNet", ssid: "HomeNet", security: "WPA/WPA2", autoconnect: true, active: true },
  { uuid: "conn-office", name: "Office", ssid: "Office", security: "Enterprise", autoconnect: true, active: false },
  { uuid: "conn-cafe", name: "Cafe Free WiFi", ssid: "Cafe Free WiFi", security: "Open", autoconnect: false, active: false },
];

const uplink = {
  active: "wifi",
  iface: "wlan1",
  ssid: "HomeNet",
  ipv4: "192.168.1.42",
  gateway: "192.168.1.1",
  internet: true,
  captive_portal: false,
  links: [
    { iface: "eth0", type: "ethernet", state: "disconnected", carrier: false, ssid: "", signal: 0, ipv4: "", primary: false },
    { iface: "wlan1", type: "wifi", state: "connected", carrier: true, ssid: "HomeNet", signal: 88, ipv4: "192.168.1.42", primary: true },
  ],
};

const devices = [
  { mac: "a4:83:e7:11:22:33", ip: "10.42.0.51", hostname: "olivers-iphone", signal: -47, connected_seconds: 5231, rx_bytes: 918273645, tx_bytes: 128374650 },
  { mac: "dc:a6:32:44:55:66", ip: "10.42.0.52", hostname: "living-room-tv", signal: -63, connected_seconds: 87210, rx_bytes: 5283746150, tx_bytes: 92837465 },
  { mac: "b8:27:eb:77:88:99", ip: "10.42.0.53", hostname: "", signal: -71, connected_seconds: 143, rx_bytes: 8273, tx_bytes: 1837 },
];

const hotspot = { running: true, ssid: "Portus", iface: "wlan0", country: "SE", clients: devices.length };

let apConfig = { ssid: "Portus", password: "changeme123", country: "SE" };

const tailscale = {
  backend_state: "Running",
  online: true,
  self: "portus-router",
  auth_url: "",
  exit_node: "",
  accept_routes: false,
  exit_nodes: [
    { host_name: "aws-eu-north", ip: "100.64.0.1", online: true, active: false },
    { host_name: "home-desktop", ip: "100.64.0.2", online: true, active: false },
    { host_name: "old-laptop", ip: "100.64.0.3", online: false, active: false },
  ],
};

let rsyncSettings = {
  flags: ["-a", "--delete"],
  bwlimit: "5m",
  server: { host: "backup.example.com", user: "backup", port: 22 },
};

const drives = [
  { name: "sda1", path: "/dev/sda1", size: "465.8G", fstype: "ext4", label: "SanDisk", mountpoint: "/mnt/sda1" },
  { name: "sdb", path: "/dev/sdb", size: "32G", fstype: "vfat", label: "USB-KEY", mountpoint: "" },
];

const appUpdate = {
  configured: true,
  current: "1.2.0",
  latest: "1.3.0",
  available: true,
  notes: "- Faster wifi scanning\n- Fix backup retry loop\n- New dark mode polish",
};

const updateAvailability = {
  app: appUpdate,
  system_packages: ["openssl", "libc6", "sudo"],
  system_count: 3,
  app_checked_at: new Date().toISOString(),
  system_checked_at: new Date().toISOString(),
};

// Browsable fake trees for the source (local) and destination (remote) pickers.
const localTree = {
  "/mnt/sda1": ["Photos", "Documents", "Videos", "notes.txt"],
  "/mnt/sda1/Photos": ["2024", "2025", "profile.jpg"],
  "/mnt/sda1/Documents": ["taxes.pdf", "resume.docx"],
};
const remoteTree = {
  "": ["backups", "photos", "archive"],
  backups: ["portus-2025-06", "portus-2025-07"],
  photos: ["family", "trips"],
};

function browse(tree, path, isRemote) {
  const key = path || (isRemote ? "" : "/mnt/sda1");
  const names = tree[key] || [];
  const sep = isRemote ? "/" : "/";
  const entries = names.map((name) => {
    const child = key ? `${key}${sep}${name}` : name;
    return { name, path: child, is_dir: !name.includes(".") };
  });
  let parent = "";
  if (key && key !== "/mnt/sda1") {
    parent = key.slice(0, key.lastIndexOf(sep));
    if (isRemote && !parent && key.includes(sep)) parent = "";
  }
  return { path: key, parent, entries };
}

// --- in-memory backup jobs -----------------------------------------------------
// A tiny stateful store so the Backup page is actually demoable: created jobs
// "run" (progress derived from elapsed time) and can be cancelled/retried.

let jobSeq = 3;
const RUN_MS = 8000; // a fake job takes ~8s to reach 100%

function newJob(fields) {
  return {
    id: fields.id,
    name: fields.name,
    type: "rsync",
    source: fields.source || "/mnt/sda1/Photos",
    dest_path: fields.dest_path || "backups/photos",
    state: fields.state || "running",
    progress: { percent: 0, bytes: 0, speed: "" },
    log: fields.log || ["rsync starting…"],
    error: fields.error,
    exit_code: fields.exit_code ?? 0,
    created_at: fields.created_at || new Date().toISOString(),
    started_at: fields.started_at,
    ended_at: fields.ended_at,
    _startMs: fields._startMs,
  };
}

const jobs = new Map();
jobs.set("job-1", newJob({
  id: "job-1", name: "Nightly photos", source: "/mnt/sda1/Photos", dest_path: "backups/photos",
  state: "succeeded", exit_code: 0, started_at: new Date(Date.now() - 60000).toISOString(),
  ended_at: new Date(Date.now() - 42000).toISOString(),
  log: ["rsync starting…", "sent 1.2G  received 4.1K", "total size is 1.2G  speedup is 1.00", "done"],
}));
jobs.get("job-1").progress = { percent: 100, bytes: 1200000000, speed: "0.00kB/s" };
jobs.set("job-2", newJob({
  id: "job-2", name: "Documents backup", source: "/mnt/sda1/Documents", dest_path: "backups/docs",
  state: "failed", exit_code: 255, error: "ssh: connect to host backup.example.com port 22: Connection refused",
  started_at: new Date(Date.now() - 30000).toISOString(), ended_at: new Date(Date.now() - 28000).toISOString(),
  log: ["rsync starting…", "ssh: connect to host backup.example.com port 22: Connection refused", "rsync error: unexplained error (code 255)"],
}));
jobs.get("job-2").progress = { percent: 0, bytes: 0, speed: "" };

// Advance a running job based on wall-clock time, so polling shows movement.
function tickJob(job) {
  if (job.state !== "running" || !job._startMs) return job;
  const elapsed = Date.now() - job._startMs;
  const pct = Math.min(100, Math.round((elapsed / RUN_MS) * 100));
  job.progress = {
    percent: pct,
    bytes: Math.round((pct / 100) * 1500000000),
    speed: pct < 100 ? "38.00MB/s" : "0.00kB/s",
  };
  if (pct >= 100) {
    job.state = "succeeded";
    job.exit_code = 0;
    job.ended_at = new Date().toISOString();
    job.log = [...job.log, "sent 1.5G  received 3.9K", "done"];
  }
  return job;
}
function jobView(job) {
  tickJob(job);
  const { _startMs, ...view } = job;
  return view;
}

// --- routing -------------------------------------------------------------------
// Each route names the subsystem `group` it belongs to; if that group is toggled
// to fail, the request short-circuits to an error before the handler runs.

const EMPTY = Symbol("204"); // handler result meaning "204 No Content"

const routes = [
  ["GET", /^\/api\/health$/, null, () => ({ status: "ok" })],
  ["GET", /^\/api\/status$/, "network", () => ({ uplink, hotspot, tailscale })],

  ["GET", /^\/api\/network\/status$/, "network", () => uplink],
  ["GET", /^\/api\/devices$/, "devices", () => devices],
  ["GET", /^\/api\/hotspot\/status$/, "hotspot", () => hotspot],

  ["POST", /^\/api\/system\/shutdown$/, "system", () => ({ status: "shutting-down" })],
  ["POST", /^\/api\/system\/reboot$/, "system", () => ({ status: "rebooting" })],

  ["GET", /^\/api\/updates$/, "updates", () => updateAvailability],
  ["GET", /^\/api\/updates\/app$/, "updates", () => appUpdate],
  ["POST", /^\/api\/updates\/app$/, "updates", () => ({ status: "started" })],
  ["GET", /^\/api\/updates\/app\/status$/, "updates", () => ({ running: false, success: true })],
  ["POST", /^\/api\/updates\/system\/check$/, "updates", () => ({ packages: updateAvailability.system_packages, count: updateAvailability.system_count })],
  ["POST", /^\/api\/updates\/system$/, "updates", () => ({ status: "started" })],
  ["GET", /^\/api\/updates\/system\/status$/, "updates", () => ({ running: false, success: true, reboot_required: false })],

  // auth — governed by state.authenticated, not the fail toggles.
  ["POST", /^\/api\/auth\/login$/, "auth", (ctx) => {
    if ((ctx.body?.password || "") === "wrong") return err(401, "invalid password");
    state.authenticated = true;
    return { authenticated: true };
  }],
  ["POST", /^\/api\/auth\/logout$/, "auth", () => { state.authenticated = false; return { authenticated: false }; }],
  ["GET", /^\/api\/auth\/session$/, "auth", () => ({ authenticated: state.authenticated, setup_complete: state.setupComplete })],
  ["POST", /^\/api\/auth\/password$/, "auth", (ctx) => {
    if ((ctx.body?.current_password || "") === "wrong") return err(400, "current password is incorrect");
    return { changed: true };
  }],

  ["GET", /^\/api\/setup\/status$/, "setup", () => ({
    setup_complete: state.setupComplete,
    interfaces: wifiInterfaces,
    defaults: { ap_iface: "wlan0", upstream_iface: "wlan1", country: "SE" },
  })],
  ["POST", /^\/api\/setup\/$/, "setup", () => { state.setupComplete = true; state.authenticated = true; return { setup_complete: true }; }],

  ["GET", /^\/api\/wifi\/interfaces$/, "wifi", () => wifiInterfaces],
  ["GET", /^\/api\/wifi\/status$/, "wifi", () => ({ configured: true, iface: "wlan1", connected: true, ssid: "HomeNet", signal: 88, ipv4: "192.168.1.42" })],
  ["POST", /^\/api\/wifi\/roles$/, "wifi", (ctx) => ({ ap_iface: ctx.body?.ap_iface || "wlan0", upstream_iface: ctx.body?.upstream_iface || "wlan1" })],
  ["GET", /^\/api\/wifi\/scan$/, "wifi", () => scanResults],
  ["POST", /^\/api\/wifi\/connect$/, "wifi", (ctx) => {
    if ((ctx.body?.password || "") === "wrong") return err(400, "authentication failed — check the password");
    return { ssid: ctx.body?.ssid || "HomeNet", status: "connected" };
  }],
  ["POST", /^\/api\/wifi\/disconnect$/, "wifi", () => ({ status: "disconnected" })],
  ["GET", /^\/api\/wifi\/connections$/, "wifi", () => savedConnections],
  ["DELETE", /^\/api\/wifi\/connections\/([^/]+)$/, "wifi", () => ({ status: "forgotten" })],
  ["POST", /^\/api\/wifi\/connections\/([^/]+)\/autoconnect$/, "wifi", (ctx) => ({ autoconnect: !!ctx.body?.enabled })],
  ["GET", /^\/api\/wifi\/ap\/config$/, "wifi", () => apConfig],
  ["PUT", /^\/api\/wifi\/ap\/config$/, "wifi", (ctx) => { apConfig = { ...apConfig, ...ctx.body }; return apConfig; }],
  ["POST", /^\/api\/wifi\/ap\/start$/, "wifi", () => ({ status: "started" })],
  ["POST", /^\/api\/wifi\/ap\/stop$/, "wifi", () => ({ status: "stopped" })],

  ["GET", /^\/api\/tailscale\/status$/, "tailscale", () => tailscale],
  ["POST", /^\/api\/tailscale\/login$/, "tailscale", () => ({ auth_url: "https://login.tailscale.com/a/mock1234" })],
  ["POST", /^\/api\/tailscale\/logout$/, "tailscale", () => ({ status: "logged-out" })],
  ["POST", /^\/api\/tailscale\/up$/, "tailscale", () => { tailscale.online = true; return { running: true }; }],
  ["POST", /^\/api\/tailscale\/down$/, "tailscale", () => { tailscale.online = false; return { running: false }; }],
  ["POST", /^\/api\/tailscale\/exit-node$/, "tailscale", (ctx) => { tailscale.exit_node = ctx.body?.ip || ""; return { exit_node: tailscale.exit_node }; }],
  ["POST", /^\/api\/tailscale\/accept-routes$/, "tailscale", (ctx) => { tailscale.accept_routes = !!ctx.body?.enabled; return { accept_routes: tailscale.accept_routes }; }],

  ["GET", /^\/api\/sync\/settings$/, "sync", () => rsyncSettings],
  ["PUT", /^\/api\/sync\/settings$/, "sync", (ctx) => { rsyncSettings = { ...rsyncSettings, ...ctx.body }; return rsyncSettings; }],
  ["POST", /^\/api\/sync\/test$/, "sync", (ctx) => {
    if ((ctx.body?.host || "") === "bad") return { reachable: false, detail: "could not resolve host" };
    return { reachable: true };
  }],
  ["GET", /^\/api\/sync\/key$/, "sync", () => ({ public_key: "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIMockKeyForDevPortusDaemon portus@router" })],
  ["GET", /^\/api\/sync\/jobs$/, "sync", () => [...jobs.values()].map(jobView)],
  ["POST", /^\/api\/sync\/jobs$/, "sync", (ctx) => {
    const id = `job-${++jobSeq}`;
    const job = newJob({ id, name: ctx.body?.name || "Backup", source: ctx.body?.source, dest_path: ctx.body?.dest_path, state: "running", started_at: new Date().toISOString(), _startMs: Date.now() });
    jobs.set(id, job);
    return jobView(job);
  }],
  ["GET", /^\/api\/sync\/jobs\/([^/]+)$/, "sync", (ctx) => {
    const job = jobs.get(ctx.params[0]);
    return job ? jobView(job) : err(404, "job not found");
  }],
  ["DELETE", /^\/api\/sync\/jobs\/([^/]+)$/, "sync", (ctx) => { jobs.delete(ctx.params[0]); return EMPTY; }],
  ["POST", /^\/api\/sync\/jobs\/([^/]+)\/cancel$/, "sync", (ctx) => {
    const job = jobs.get(ctx.params[0]);
    if (!job) return err(404, "job not found");
    job.state = "cancelled"; job._startMs = undefined; job.ended_at = new Date().toISOString();
    return { status: "cancelled" };
  }],
  ["POST", /^\/api\/sync\/jobs\/([^/]+)\/retry$/, "sync", (ctx) => {
    const old = jobs.get(ctx.params[0]);
    if (!old) return err(404, "job not found");
    const id = `job-${++jobSeq}`;
    const job = newJob({ id, name: old.name, source: old.source, dest_path: old.dest_path, state: "running", started_at: new Date().toISOString(), _startMs: Date.now() });
    jobs.set(id, job);
    return jobView(job);
  }],
  ["GET", /^\/api\/sync\/drives$/, "sync", () => drives],
  ["POST", /^\/api\/sync\/drives\/mount$/, "sync", (ctx) => {
    const d = drives.find((x) => x.path === ctx.body?.device);
    if (d) d.mountpoint = `/mnt/${d.name}`;
    return { mountpoint: d ? d.mountpoint : "/mnt/unknown" };
  }],
  ["POST", /^\/api\/sync\/drives\/unmount$/, "sync", (ctx) => {
    const d = drives.find((x) => x.path === ctx.body?.device);
    if (d) d.mountpoint = "";
    return { status: "unmounted" };
  }],
  ["GET", /^\/api\/sync\/browse$/, "sync", (ctx) => browse(localTree, ctx.query.path, false)],
  ["GET", /^\/api\/sync\/browse\/remote$/, "sync", (ctx) => browse(remoteTree, ctx.query.path, true)],
  ["POST", /^\/api\/sync\/browse\/remote\/mkdir$/, "sync", (ctx) => ({ path: ctx.body?.path || "" })],
];

// A handler can return this to signal a specific HTTP error.
class HttpError {
  constructor(status, message) { this.status = status; this.message = message; }
}
function err(status, message) { return new HttpError(status, message); }

// Public endpoints reachable without a session (mirrors the Go `gate`).
function isPublic(method, path) {
  if (path === "/api/health") return true;
  if (path.startsWith("/api/setup")) return true;
  if (path === "/api/wifi/interfaces") return true;
  if (path.startsWith("/api/auth/")) return true;
  // During the setup phase the wizard's Internet step scans + joins networks
  // before any session exists (mirrors the Go gate's allowedDuringSetup).
  if (!state.setupComplete && (path === "/api/wifi/scan" || path === "/api/wifi/connect")) return true;
  return false;
}

// --- server --------------------------------------------------------------------

const server = createServer(async (req, res) => {
  const url = new URL(req.url, `http://localhost:${PORT}`);
  const path = url.pathname;
  const method = req.method;

  // CORS-friendly for any tooling that hits it directly (Vite proxies same-origin).
  res.setHeader("Access-Control-Allow-Origin", "*");
  res.setHeader("Access-Control-Allow-Methods", "GET,POST,PUT,DELETE,OPTIONS");
  res.setHeader("Access-Control-Allow-Headers", "Content-Type");
  if (method === "OPTIONS") { res.writeHead(204); return res.end(); }

  // Dev control plane -----------------------------------------------------------
  if (path === "/__mock" || path === "/") return sendHtml(res, controlPanel());
  if (path === "/__mock/state" && method === "GET") return sendJson(res, 200, publicState());
  if (path === "/__mock/state" && method === "POST") {
    const body = await readBody(req);
    if (body && typeof body === "object") {
      if ("authenticated" in body) state.authenticated = !!body.authenticated;
      if ("setupComplete" in body) state.setupComplete = !!body.setupComplete;
      if (body.fail && typeof body.fail === "object") {
        for (const g of GROUPS) if (g in body.fail) state.fail[g] = !!body.fail[g];
      }
    }
    return sendJson(res, 200, publicState());
  }

  // API routes ------------------------------------------------------------------
  if (path.startsWith("/api/")) {
    // Auth gate: after setup, non-public endpoints need a session.
    if (!isPublic(method, path) && !state.authenticated) {
      return sendJson(res, 401, { error: "not authenticated" });
    }

    for (const [m, re, group, handler] of routes) {
      if (m !== method) continue;
      const match = re.exec(path);
      if (!match) continue;

      // Forced-error injection for the toggled subsystem.
      if (group && state.fail[group]) {
        return sendJson(res, 500, { error: `${group} backend error (mock: forced failure)` });
      }

      const ctx = {
        params: match.slice(1).map(decodeURIComponent),
        query: Object.fromEntries(url.searchParams),
        body: ["POST", "PUT", "DELETE"].includes(method) ? await readBody(req) : undefined,
      };
      let result;
      try {
        result = handler(ctx);
      } catch (e) {
        return sendJson(res, 500, { error: `mock handler threw: ${e.message}` });
      }
      if (result instanceof HttpError) return sendJson(res, result.status, { error: result.message });
      if (result === EMPTY) { res.writeHead(204); return res.end(); }
      return sendJson(res, 200, result);
    }
    return sendJson(res, 404, { error: `no mock route for ${method} ${path}` });
  }

  sendJson(res, 404, { error: "not found (this is the mock API; open /__mock)" });
});

function publicState() {
  return { authenticated: state.authenticated, setupComplete: state.setupComplete, fail: state.fail, groups: GROUPS };
}

function readBody(req) {
  return new Promise((resolve) => {
    let data = "";
    req.on("data", (c) => (data += c));
    req.on("end", () => {
      if (!data) return resolve(undefined);
      try { resolve(JSON.parse(data)); } catch { resolve(undefined); }
    });
  });
}

function sendJson(res, status, obj) {
  const s = JSON.stringify(obj);
  res.writeHead(status, { "Content-Type": "application/json" });
  res.end(s);
}
function sendHtml(res, html) {
  res.writeHead(200, { "Content-Type": "text/html; charset=utf-8" });
  res.end(html);
}

function controlPanel() {
  return `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8" />
<meta name="viewport" content="width=device-width, initial-scale=1" />
<title>Portus mock — control panel</title>
<style>
  :root { color-scheme: light dark; }
  body { font: 15px/1.5 system-ui, sans-serif; max-width: 640px; margin: 2rem auto; padding: 0 1rem; }
  h1 { font-size: 1.3rem; } h2 { font-size: 1rem; margin-top: 1.6rem; color: #888; text-transform: uppercase; letter-spacing: .05em; }
  .row { display: flex; align-items: center; justify-content: space-between; padding: .5rem .75rem; border: 1px solid #8883; border-radius: 8px; margin: .35rem 0; }
  .row.on { border-color: #e0533a; background: #e0533a1a; }
  code { background: #8882; padding: .1rem .35rem; border-radius: 4px; }
  .hint { color: #888; font-size: .85rem; }
  input[type=checkbox] { width: 18px; height: 18px; }
</style>
</head>
<body>
  <h1>🚢 Portus mock — control panel</h1>
  <p class="hint">Flip a subsystem on to make its endpoints return <code>500 {"error": …}</code> instead of data.
  Changes apply live — just refetch in the app. UI on <code>:5173</code>, API here on <code>:${PORT}</code>.</p>

  <h2>App phase</h2>
  <div class="row"><label for="authenticated">Authenticated <span class="hint">(off → 401s, app shows Login)</span></label><input type="checkbox" id="authenticated" /></div>
  <div class="row"><label for="setupComplete">Setup complete <span class="hint">(off → app shows the first-boot wizard)</span></label><input type="checkbox" id="setupComplete" /></div>

  <h2>Force subsystem errors</h2>
  <div id="groups"></div>

  <p class="hint" style="margin-top:1.5rem">Also try these payload-driven errors (no toggle needed):
  login with password <code>wrong</code>, wifi connect with password <code>wrong</code>, sync test with host <code>bad</code>.</p>

<script>
const groupsEl = document.getElementById("groups");
const authEl = document.getElementById("authenticated");
const setupEl = document.getElementById("setupComplete");

async function load() {
  const s = await (await fetch("/__mock/state")).json();
  authEl.checked = s.authenticated;
  setupEl.checked = s.setupComplete;
  groupsEl.innerHTML = "";
  for (const g of s.groups) {
    const on = s.fail[g];
    const row = document.createElement("label");
    row.className = "row" + (on ? " on" : "");
    row.innerHTML = '<span>' + g + '</span>';
    const cb = document.createElement("input");
    cb.type = "checkbox"; cb.checked = on;
    cb.onchange = () => save({ fail: { [g]: cb.checked } });
    row.appendChild(cb);
    groupsEl.appendChild(row);
  }
}
async function save(patch) {
  await fetch("/__mock/state", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(patch) });
  load();
}
authEl.onchange = () => save({ authenticated: authEl.checked });
setupEl.onchange = () => save({ setupComplete: setupEl.checked });
load();
</script>
</body>
</html>`;
}

server.listen(PORT, () => {
  console.log(`Portus mock API on http://localhost:${PORT}`);
  console.log(`  control panel:  http://localhost:${PORT}/__mock`);
  console.log(`  point the UI here with:  npm run dev   (Vite proxies /api → :${PORT})`);
});
