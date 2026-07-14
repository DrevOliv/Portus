// Thin typed client over the Go API. Every call is same-origin (the SPA is
// served by the daemon), cookies carry the session, and failures throw an
// ApiError carrying the server's {"error": "..."} message so the UI can show it.

import type {
  AdblockConfig,
  ApConfig,
  AppUpdateInfo,
  AppUpdateState,
  BrowseListing,
  ConnectedDevice,
  Drive,
  HotspotStatus,
  RsyncSettings,
  SavedConnection,
  SetupRequest,
  SetupStatus,
  SyncJob,
  SystemUpdateState,
  TailscaleStatus,
  UpdateAvailability,
  Uplink,
  WifiConnectRequest,
  WifiInterface,
  WifiLinkStatus,
  WifiNetwork,
} from "./types";

export class ApiError extends Error {
  status: number;
  constructor(status: number, message: string) {
    super(message);
    this.name = "ApiError";
    this.status = status;
  }
}

async function request<T>(
  method: string,
  path: string,
  body?: unknown,
): Promise<T> {
  const res = await fetch(path, {
    method,
    credentials: "same-origin",
    headers: body !== undefined ? { "Content-Type": "application/json" } : undefined,
    body: body !== undefined ? JSON.stringify(body) : undefined,
  });

  // 204 or empty body: nothing to parse.
  const text = await res.text();
  const data = text ? JSON.parse(text) : {};

  if (!res.ok) {
    // A dropped/expired session anywhere in the app should bounce us to login.
    // Broadcast it so the root can re-evaluate auth without prop-drilling.
    if (res.status === 401) window.dispatchEvent(new Event("pr:unauthorized"));
    const msg = (data && data.error) || `${res.status} ${res.statusText}`;
    throw new ApiError(res.status, msg);
  }
  return data as T;
}

const get = <T>(path: string) => request<T>("GET", path);
const post = <T>(path: string, body?: unknown) => request<T>("POST", path, body);
const put = <T>(path: string, body?: unknown) => request<T>("PUT", path, body);
const del = <T>(path: string) => request<T>("DELETE", path);

export const api = {
  health: () => get<{ status: string }>("/api/health"),

  // Which uplink the router is actually using (ethernet vs wifi) + every link.
  network: {
    status: () => get<Uplink>("/api/network/status"),
  },

  // Devices currently associated with the hotspot (live, from hostapd).
  devices: () => get<ConnectedDevice[]>("/api/devices"),

  auth: {
    session: () => get<{ authenticated: boolean; setup_complete: boolean }>("/api/auth/session"),
    login: (password: string) =>
      post<{ authenticated: boolean }>("/api/auth/login", { password }),
    logout: () => post<{ authenticated: boolean }>("/api/auth/logout"),
    changePassword: (current_password: string, new_password: string) =>
      post<{ changed: boolean }>("/api/auth/password", { current_password, new_password }),
  },

  setup: {
    status: () => get<SetupStatus>("/api/setup/status"),
    submit: (req: SetupRequest) => post<{ setup_complete: boolean }>("/api/setup/", req),
  },

  wifi: {
    interfaces: () => get<WifiInterface[]>("/api/wifi/interfaces"),
    status: () => get<WifiLinkStatus>("/api/wifi/status"),
    // iface overrides which interface to scan on (used by the setup wizard,
    // where no upstream is configured yet); omitted, the daemon uses the
    // configured upstream interface.
    scan: (iface?: string) =>
      get<WifiNetwork[]>(iface ? `/api/wifi/scan?iface=${encodeURIComponent(iface)}` : "/api/wifi/scan"),
    connect: (body: WifiConnectRequest) =>
      post<{ ssid: string; status: string }>("/api/wifi/connect", body),
    connections: () => get<SavedConnection[]>("/api/wifi/connections"),
    forget: (uuid: string) => del<{ status: string }>(`/api/wifi/connections/${encodeURIComponent(uuid)}`),
    setAutoconnect: (uuid: string, enabled: boolean) =>
      post<{ autoconnect: boolean }>(`/api/wifi/connections/${encodeURIComponent(uuid)}/autoconnect`, { enabled }),
    disconnect: () => post<{ status: string }>("/api/wifi/disconnect"),
    setRoles: (ap_iface: string, upstream_iface: string) =>
      post<{ ap_iface: string; upstream_iface: string }>("/api/wifi/roles", {
        ap_iface,
        upstream_iface,
      }),
    apStart: () => post<{ status: string }>("/api/wifi/ap/start"),
    apStop: () => post<{ status: string }>("/api/wifi/ap/stop"),
    apConfig: () => get<ApConfig>("/api/wifi/ap/config"),
    setApConfig: (c: ApConfig) => put<ApConfig>("/api/wifi/ap/config", c),
    adblock: () => get<AdblockConfig>("/api/wifi/ap/adblock"),
    setAdblock: (enabled: boolean) => put<AdblockConfig>("/api/wifi/ap/adblock", { enabled }),
  },

  hotspot: {
    status: () => get<HotspotStatus>("/api/hotspot/status"),
  },

  system: {
    shutdown: () => post<{ status: string }>("/api/system/shutdown"),
    reboot: () => post<{ status: string }>("/api/system/reboot"),
  },

  // Software updates: cached availability (badge/banner), the app self-updater,
  // and the system (apt) package updater.
  updates: {
    availability: () => get<UpdateAvailability>("/api/updates"),
    appCheck: () => get<AppUpdateInfo>("/api/updates/app"),
    appApply: () => post<{ status: string }>("/api/updates/app"),
    appStatus: () => get<AppUpdateState>("/api/updates/app/status"),
    systemCheck: () => post<{ packages: string[]; count: number }>("/api/updates/system/check"),
    systemApply: (full = false) => post<{ status: string }>("/api/updates/system", { full }),
    systemStatus: () => get<SystemUpdateState>("/api/updates/system/status"),
  },

  tailscale: {
    status: () => get<TailscaleStatus>("/api/tailscale/status"),
    login: () => post<{ auth_url: string }>("/api/tailscale/login"),
    logout: () => post<{ status: string }>("/api/tailscale/logout"),
    up: () => post<{ running: boolean }>("/api/tailscale/up"),
    down: () => post<{ running: boolean }>("/api/tailscale/down"),
    setExitNode: (ip: string) =>
      post<{ exit_node: string }>("/api/tailscale/exit-node", { ip }),
    setAcceptRoutes: (enabled: boolean) =>
      post<{ accept_routes: boolean }>("/api/tailscale/accept-routes", { enabled }),
  },

  // Backup jobs, their persistent rsync settings, and the storage (drives +
  // folder browsing) behind picking a source and destination.
  sync: {
    settings: () => get<RsyncSettings>("/api/sync/settings"),
    setSettings: (s: RsyncSettings) => put<RsyncSettings>("/api/sync/settings", s),
    testServer: (server: { host: string; user: string; port: number }) =>
      post<{ reachable: boolean; detail?: string }>("/api/sync/test", server),
    serverKey: () => get<{ public_key: string }>("/api/sync/key"),

    jobs: () => get<SyncJob[]>("/api/sync/jobs"),
    job: (id: string) => get<SyncJob>(`/api/sync/jobs/${id}`),
    createJob: (body: { name: string; source: string; dest_path: string }) =>
      post<SyncJob>("/api/sync/jobs", body),
    cancelJob: (id: string) => post<{ status: string }>(`/api/sync/jobs/${id}/cancel`),
    retryJob: (id: string) => post<SyncJob>(`/api/sync/jobs/${id}/retry`),
    removeJob: (id: string) => del<void>(`/api/sync/jobs/${id}`),

    drives: () => get<Drive[]>("/api/sync/drives"),
    mount: (device: string) => post<{ mountpoint: string }>("/api/sync/drives/mount", { device }),
    unmount: (device: string) => post<{ status: string }>("/api/sync/drives/unmount", { device }),

    browse: (path: string) =>
      get<BrowseListing>(`/api/sync/browse?path=${encodeURIComponent(path)}`),
    browseRemote: (path: string) =>
      get<BrowseListing>(`/api/sync/browse/remote?path=${encodeURIComponent(path)}`),
    remoteMkdir: (path: string) => post<{ path: string }>("/api/sync/browse/remote/mkdir", { path }),
  },
};
