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

// --- per-service status shapes (mirror internal/api handlers) ---

export interface UplinkLink {
  iface: string;
  type: "ethernet" | "wifi";
  state: string; // "connected" | "disconnected" | "unavailable" | ...
  carrier: boolean;
  ssid: string;
  signal: number; // 0–100 (wifi)
  ipv4: string;
  primary: boolean; // owns the default route
}

export interface Uplink {
  active: "ethernet" | "wifi" | "none";
  iface: string;
  ssid: string;
  ipv4: string;
  gateway: string;
  links: UplinkLink[];
}

export interface WifiLinkStatus {
  configured: boolean; // an upstream wifi interface is assigned
  iface: string;
  connected: boolean;
  ssid: string;
  signal: number; // 0–100
  ipv4: string;
}

export interface HotspotStatus {
  running: boolean;
  ssid: string;
  iface: string;
  country: string;
  clients: number;
}

export interface ConnectedDevice {
  mac: string;
  ip: string;
  hostname: string;
  signal: number; // dBm
  connected_seconds: number;
  rx_bytes: number;
  tx_bytes: number;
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
  accept_routes: boolean;
  exit_nodes: TailscaleExitNode[];
}
