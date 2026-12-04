import { QueryClient, useQuery } from "@tanstack/react-query";
import i18n from "./i18n";
export const client = new QueryClient({
  defaultOptions: { queries: { retry: 1, staleTime: 3000 } },
});
export interface NodeKernel {
  kernel_type: string;
  enabled: boolean;
  installed: boolean;
  running: boolean;
  version: string;
  config_hash: string;
  status: string;
  last_error: string;
}
export interface LatencyTarget {
  name: string;
  host: string;
  port: number;
  enabled: boolean;
}
export interface NodeLatencyTargets {
  points: string[];
}
export interface LatencyPointResult {
  name: string;
  ok: boolean;
  latency_ms: number;
  loss_pct: number;
  error?: string;
}
export interface NodeLatency {
  updated_at: number;
  points: LatencyPointResult[];
}
export interface LatencyHistoryPoint {
  ts: number;
  ok: boolean;
  latency_ms: number;
  loss_pct: number;
}
export interface LatencyHistorySeries {
  name: string;
  points: LatencyHistoryPoint[];
}
export interface LatencyHistory {
  node_id: number;
  range: "24h" | "7d";
  series: LatencyHistorySeries[];
}
export interface TelegramEvents {
  host_offline: boolean;
  latency_alert: boolean;
  quota_alert: boolean;
  expiry_alert: boolean;
}
export interface TelegramConfig {
  enabled: boolean;
  bot_token: string;
  chat_id: string;
  api_base: string;
  cooldown_minutes: number;
  latency_threshold_ms: number;
  loss_threshold_pct: number;
  quota_threshold_pct: number;
  events: TelegramEvents;
}
export interface NotificationLog {
  id: number;
  event_type: string;
  target_key: string;
  title: string;
  message: string;
  status: "sent" | "failed";
  error: string;
  created_at: number;
}
export interface SubPullLog {
  id: number;
  user_id: number;
  client_ip: string;
  user_agent: string;
  format: string;
  endpoint_count: number;
  pulled_at: number;
}
export interface SubPullHistory {
  user_id: number;
  range: "24h" | "7d";
  total_pulls: number;
  unique_ips: number;
  logs: SubPullLog[];
}
export interface NodeUnlockConfig {
  enabled: boolean;
  type: "" | "socks5" | "http" | "wireguard";
  mode: "all" | "rules";
  server?: string;
  port?: number;
  username?: string;
  password?: string;
  wg_private_key?: string;
  wg_peer_public_key?: string;
  wg_endpoint?: string;
  wg_local_addrs?: string[];
  wg_reserved?: number[];
  wg_mtu?: number;
  rule_presets?: string[];
  custom_domains?: string[];
}
export interface NodeRouting {
  block_bt: boolean;
  block_private: boolean;
  unlock?: NodeUnlockConfig | null;
}
export interface ExternalNodeConfig {
  uuid?: string;
  password?: string;
  transport?: string;
  ws_path?: string;
  ws_host?: string;
  grpc_service_name?: string;
  xhttp_path?: string;
  xhttp_host?: string;
  xhttp_mode?: string;
  security?: string;
  sni?: string;
  alpn?: string[];
  insecure?: boolean;
  reality_public_key?: string;
  reality_short_id?: string;
  fingerprint?: string;
  flow?: string;
  ss_method?: string;
  hy2_up_mbps?: number;
  hy2_down_mbps?: number;
  hy2_obfs_pass?: string;
  tuic_congestion?: string;
}
export interface ExternalNode {
  id: number;
  name: string;
  protocol: string;
  host: string;
  port: number;
  config_json: string;
  raw_uri: string;
  tags: string[];
  enabled: boolean;
  sort_order: number;
  remark: string;
  created_at: string;
  updated_at: string;
}
export interface Relay {
  id: number;
  name: string;
  mode: "client_chain" | "server_detour";
  entry_inbound_id: number;
  exit_type: "inbound" | "external";
  exit_inbound_id: number | null;
  exit_external_id: number | null;
  tags: string[];
  enabled: boolean;
  sort_order: number;
  remark: string;
  created_at: string;
  updated_at: string;
}
export interface Node {
  routing?: NodeRouting | null;
  id: number;
  name: string;
  host: string;
  tags: string[];
  token: string;
  enabled: boolean;
  traffic_limit: number;
  traffic_used: number;
  upload_used: number;
  download_used: number;
  traffic_multiplier: number;
  reset_day: number;
  expire_at: string | null;
  remark: string;
  os: string;
  arch: string;
  agent_version: string;
  last_seen_at: string | null;
  created_at: string;
  updated_at: string;
  online: boolean;
  cpu_percent: number;
  mem_used: number;
  mem_total: number;
  disk_used: number;
  disk_total: number;
  latency_targets: NodeLatencyTargets | null;
  latency?: NodeLatency;
  up_rate: number;
  down_rate: number;
  active_connections: number;
  inbound_count: number;
  uptime_sec: number;
  kernels: NodeKernel[];
}
export interface Dashboard {
  nodes_total: number;
  nodes_online: number;
  nodes_expiring: number;
  inbounds_total: number;
  inbounds_enabled: number;
  users_total: number;
  users_active: number;
  users_expiring: number;
  certs_total: number;
  certs_expiring: number;
  total_upload: number;
  total_download: number;
  total_up_rate: number;
  total_down_rate: number;
  active_connections: number;
  nodes: Node[];
  top_users: User[];
}
export interface Admin {
  id: number;
  username: string;
  created_at: string;
}
export interface Settings {
  telegram: TelegramConfig;
  hub_public_url: string;
  sub_path: string;
  github_proxy: string;
  default_theme: string;
  traffic_retention_days: number;
  latency_targets: LatencyTarget[];
  version: string;
}
export interface Install {
  hub_url: string;
  node_token: string;
  systemd_cmd: string;
  binary_cmd: string;
  docker_compose: string;
}
export function logout() {
  localStorage.removeItem("token");
  client.clear();
  location.replace("/login");
}
export class ApiError extends Error {
  constructor(
    readonly status: number,
    message: string,
  ) {
    super(message);
  }
}
async function authenticatedFetch(path: string, init?: RequestInit) {
  const token = localStorage.getItem("token");
  const headers = new Headers(init?.headers);
  if (token) headers.set("Authorization", `Bearer ${token}`);
  const res = await fetch(`/api/${path}`, { ...init, headers });
  if (res.status === 401) {
    localStorage.removeItem("token");
    if (location.pathname !== "/login") logout();
  }
  if (!res.ok) {
    const err = await res.json().catch(() => ({}));
    throw new ApiError(res.status, err.error || i18n.t("failed"));
  }
  return res;
}
export async function api<T>(
  path: string,
  method = "GET",
  body?: unknown,
): Promise<T> {
  const res = await authenticatedFetch(path, {
    method,
    headers: body ? { "Content-Type": "application/json" } : undefined,
    body: body ? JSON.stringify(body) : undefined,
  });
  return res.json();
}
export async function downloadBackup() {
  const res = await authenticatedFetch("backup/export");
  const disposition = res.headers.get("Content-Disposition") ?? "";
  const filename = /filename\s*=\s*(?:"([^"]+)"|([^;\s]+))/i.exec(disposition);
  const link = document.createElement("a");
  link.download = filename?.[1] ?? filename?.[2] ?? "nodahub-backup.json";
  link.href = URL.createObjectURL(await res.blob());
  document.body.append(link);
  link.click();
  link.remove();
  window.setTimeout(() => URL.revokeObjectURL(link.href), 1000);
}
export async function restoreBackup(file: File) {
  // Send the original bytes so 64-bit IDs and traffic counters keep their precision.
  await authenticatedFetch("backup/restore", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: file,
  });
}
export function useResource<T>(path: string, interval?: number) {
  return useQuery({
    queryKey: [path],
    queryFn: () => api<T>(path),
    refetchInterval: interval,
  });
}
export function bytes(n: number) {
  const units = ["B", "KB", "MB", "GB", "TB", "PB"];
  const i = Math.min(
    units.length - 1,
    Math.max(0, Math.floor(Math.log(Math.max(1, n)) / Math.log(1024))),
  );
  return `${Intl.NumberFormat(i18n.language, { maximumFractionDigits: 1 }).format(n / 1024 ** i)} ${units[i]}`;
}
export interface Certificate {
  id: number;
  name: string;
  domain: string;
  san_domains: string[];
  provider: "acme" | "self_signed" | "manual";
  acme_challenge: string;
  auto_renew: boolean;
  not_after: number;
  last_error: string;
  in_use_count: number;
  created_at: string;
  updated_at: string;
}
export interface TrafficPoint {
  hour: number;
  upload: number;
  download: number;
}
export interface NodeTraffic {
  node_id: number;
  node_name: string;
  upload: number;
  download: number;
}
export interface UserTraffic {
  user_id: number;
  username: string;
  upload: number;
  download: number;
}
export interface TrafficSummary {
  range: "24h" | "7d" | "30d" | "all";
  total_upload: number;
  total_download: number;
  series: TrafficPoint[];
  by_node: NodeTraffic[];
  by_user: UserTraffic[];
  by_protocol: {
    protocol: string;
    kernel_type: string;
    upload: number;
    download: number;
  }[];
}
export interface AccessPolicy {
  mode: "all" | "filtered";
  node_ids: number[];
  inbound_ids: number[];
  tags: string[];
  protocols: string[];
}
interface Quota {
  traffic_limit: number;
  traffic_used: number;
  upload_used: number;
  download_used: number;
  reset_day: number;
  expire_at: number;
}
export interface User extends Quota {
  pull_count_24h: number;
  unique_ips_24h: number;
  id: number;
  username: string;
  sub_token: string;
  uuid: string;
  password: string;
  enabled: boolean;
  policy: AccessPolicy;
  remark: string;
  created_at: string;
  updated_at: string;
}
export interface SubTemplate {
  id: number;
  name: string;
  format: "mihomo" | "singbox";
  content: string;
  is_default: boolean;
  created_at: string;
  updated_at: string;
}
export interface PublicEndpoint {
  source?: string;
  dialer_proxy?: string;
  name: string;
  node_name: string;
  tags: string[];
  kernel_type: string;
  protocol: string;
  transport: string;
  security: string;
  online: boolean;
  uri: string;
}
export interface PublicSubInfo extends Quota {
  username: string;
  status: "active" | "disabled" | "expired" | "exhausted";
  sub_url: string;
  urls: Record<"auto" | "mihomo" | "singbox" | "uri" | "base64", string>;
  endpoints: PublicEndpoint[];
}
