// Thin typed client over the Go API. Every call is same-origin (the SPA is
// served by the daemon), cookies carry the session, and failures throw an
// ApiError carrying the server's {"error": "..."} message so the UI can show it.

import type {
  SetupRequest,
  SetupStatus,
  SystemStatus,
  TailscaleStatus,
  WifiInterface,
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

export const api = {
  health: () => get<{ status: string }>("/api/health"),
  status: () => get<SystemStatus>("/api/status"),

  auth: {
    session: () => get<{ authenticated: boolean; setup_complete: boolean }>("/api/auth/session"),
    login: (password: string) =>
      post<{ authenticated: boolean }>("/api/auth/login", { password }),
    logout: () => post<{ authenticated: boolean }>("/api/auth/logout"),
  },

  setup: {
    status: () => get<SetupStatus>("/api/setup/status"),
    submit: (req: SetupRequest) => post<{ setup_complete: boolean }>("/api/setup/", req),
  },

  wifi: {
    interfaces: () => get<WifiInterface[]>("/api/wifi/interfaces"),
    scan: () => get<WifiNetwork[]>("/api/wifi/scan"),
    connect: (ssid: string, password: string) =>
      post<{ ssid: string; status: string }>("/api/wifi/connect", { ssid, password }),
    setRoles: (ap_iface: string, upstream_iface: string) =>
      post<{ ap_iface: string; upstream_iface: string }>("/api/wifi/roles", {
        ap_iface,
        upstream_iface,
      }),
    apStart: () => post<{ status: string }>("/api/wifi/ap/start"),
    apStop: () => post<{ status: string }>("/api/wifi/ap/stop"),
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
};
