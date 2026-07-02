// Mirrors of the JSON shapes the Go API returns. Keep these in sync with the
// structs in internal/api, internal/wifi and internal/tailscale.

export interface WifiInterface {
  name: string;
  ap_capable: boolean;
}

export interface WifiNetwork {
  ssid: string;
  signal: number; // 0–100
  security: string; // "WPA2", "WPA3", "Open", ...
}

export interface SetupDefaults {
  ap_iface: string;
  upstream_iface: string;
}

export interface SetupStatus {
  setup_complete: boolean;
  interfaces: WifiInterface[];
  defaults: SetupDefaults;
}

export interface SetupRequest {
  admin_password: string;
  ap_ssid: string;
  ap_password: string;
  ap_iface: string;
  upstream_iface: string;
  country: string;
  upstream_ssid?: string;
  upstream_password?: string;
}

export interface SystemStatus {
  setup_complete: boolean;
  ap: { ssid: string; iface: string; country: string; running: boolean };
  upstream: { mode: "wifi" | "ethernet"; iface: string };
  interfaces: WifiInterface[];
}

export interface TailscaleExitNode {
  host_name: string;
  ip: string;
  online: boolean;
  active: boolean;
}

export interface TailscaleStatus {
  backend_state: string; // "Running", "Stopped", "NeedsLogin", ...
  online: boolean;
  self: string;
  auth_url: string;
  exit_node: string;
  exit_nodes: TailscaleExitNode[];
}
