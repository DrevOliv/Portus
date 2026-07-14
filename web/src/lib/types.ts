// Mirrors of the JSON shapes the Go API returns. Keep these in sync with the
// structs in internal/api, internal/wifi and internal/tailscale.

export interface WifiInterface {
  name: string;
  ap_capable: boolean;
}

export interface WifiNetwork {
  ssid: string;
  signal: number; // 0–100
  security: string; // "WPA2", "WPA3", "Open", "WPA2-Enterprise", ...
  enterprise: boolean; // WPA-Enterprise (802.1X): needs a username, not a shared password
}

// The body of POST /api/wifi/connect. For a personal network only password is
// set; for an enterprise (802.1X) network identity + password (+ optional EAP
// details) are set.
export interface WifiConnectRequest {
  ssid: string;
  iface?: string; // override the interface to join on (setup wizard); omit post-setup
  password?: string;
  identity?: string;
  anonymous_identity?: string;
  eap?: string; // "peap" | "ttls"
  phase2?: string; // "mschapv2"
}

// The credential fields of a join (everything except the SSID) — what the join
// form collects and hands back.
export type WifiCredentials = Omit<WifiConnectRequest, "ssid">;

// A Wi-Fi network the router remembers (a NetworkManager profile it can auto-join).
export interface SavedConnection {
  uuid: string; // stable id, used to forget it
  name: string;
  ssid: string;
  security: string; // "Open" | "WPA/WPA2" | "WPA3" | "Enterprise"
  autoconnect: boolean;
  active: boolean; // currently in use
}

export interface SetupDefaults {
  ap_iface: string;
  upstream_iface: string;
  country: string; // best-effort regulatory country detected on first boot ("" if unknown)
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
  internet: boolean; // true = reached the public internet, not just linked to a network
  captive_portal: boolean; // hijacked by a sign-in page (accept-terms / login network)
}

// The access-point settings the admin can edit (name, WPA2 passphrase, country).
export interface ApConfig {
  ssid: string;
  password: string;
  country: string;
}

export interface WifiLinkStatus {
  configured: boolean; // an upstream wifi interface is assigned
  iface: string;
  connected: boolean;
  ssid: string;
  signal: number; // 0–100
  ipv4: string;
}

// DNS ad/tracker blocking for the whole hotspot — a simple on/off.
export interface AdblockConfig {
  enabled: boolean;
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

// --- backup / sync (mirror internal/jobs and internal/storage) ---

export interface RsyncServer {
  host: string;
  user: string;
  port: number; // 0 => ssh default (22)
}

// The persistent rsync settings: flags + bandwidth cap + destination server.
export interface RsyncSettings {
  flags: string[];
  bwlimit: string; // rsync --bwlimit value, e.g. "5m"; "" = unlimited
  server: RsyncServer;
}

export type JobState = "queued" | "running" | "succeeded" | "failed" | "cancelled";

export interface JobProgress {
  percent: number; // 0–100
  bytes: number;
  speed: string; // e.g. "1.20MB/s"
}

// An ephemeral, run-once backup job with its live state.
export interface SyncJob {
  id: string;
  name: string;
  type: string; // "rsync"
  source: string; // absolute path on the Pi
  dest_path: string; // folder on the destination server
  state: JobState;
  progress: JobProgress;
  log: string[];
  error?: string;
  exit_code: number;
  created_at: string;
  started_at?: string;
  ended_at?: string;
}

export interface Drive {
  name: string; // e.g. "sda1"
  path: string; // e.g. "/dev/sda1"
  size: string; // human-readable
  fstype: string;
  label: string; // volume label (for display)
  mountpoint: string; // "" if not mounted
}

// --- updates (mirror internal/updates) ---

export interface AppUpdateInfo {
  configured: boolean; // false when no release manifest URL is set
  current: string;
  latest: string;
  available: boolean;
  notes: string;
}

// The cached "is anything to update?" snapshot the UI polls for the badge/banner.
export interface UpdateAvailability {
  app: AppUpdateInfo;
  system_packages: string[];
  system_count: number;
  app_checked_at?: string;
  system_checked_at?: string;
}

export interface AppUpdateState {
  running: boolean;
  success: boolean;
  error?: string;
}

export interface SystemUpdateState {
  running: boolean;
  success: boolean;
  error?: string;
  reboot_required: boolean;
}

export interface BrowseEntry {
  name: string;
  path: string;
  is_dir: boolean;
}

export interface BrowseListing {
  path: string;
  parent: string; // "" when at the root
  entries: BrowseEntry[];
}
