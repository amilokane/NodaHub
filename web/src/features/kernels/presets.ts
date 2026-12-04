import { api } from "../../api";
import type { KernelCapabilities } from "./types";

export const ssMethods = [
  "2022-blake3-aes-128-gcm",
  "2022-blake3-aes-256-gcm",
  "2022-blake3-chacha20-poly1305",
  "aes-128-gcm",
  "aes-256-gcm",
  "chacha20-ietf-poly1305",
  "xchacha20-ietf-poly1305",
];
interface PresetDefinition {
  id: string;
  kernel?: string;
  protocol: string;
  transport: string;
  security: string;
  port: number;
  fields?: Record<string, string>;
}
const reality = {
  reality_dest: "www.microsoft.com:443",
  reality_server_names: "www.microsoft.com",
  fingerprint: "chrome",
};
export const presets = [
  {
    id: "vision",
    protocol: "vless",
    transport: "tcp",
    security: "reality",
    port: 443,
    fields: { ...reality, flow: "xtls-rprx-vision" },
  },
  {
    id: "hy2",
    kernel: "singbox",
    protocol: "hysteria2",
    transport: "udp",
    security: "tls",
    port: 443,
    fields: { alpn: "h3" },
  },
  {
    id: "anytls",
    kernel: "singbox",
    protocol: "anytls",
    transport: "tcp",
    security: "tls",
    port: 443,
  },
  {
    id: "tuic",
    kernel: "singbox",
    protocol: "tuic",
    transport: "udp",
    security: "tls",
    port: 8443,
    fields: { tuic_congestion: "bbr", alpn: "h3" },
  },
  {
    id: "xhttp",
    kernel: "xray",
    protocol: "vless",
    transport: "xhttp",
    security: "reality",
    port: 443,
    fields: { ...reality, xhttp_path: "/", xhttp_mode: "auto" },
  },
  {
    id: "ss",
    protocol: "shadowsocks",
    transport: "tcp",
    security: "none",
    port: 8388,
    fields: { ss_method: ssMethods[0] },
  },
  {
    id: "trojan",
    protocol: "trojan",
    transport: "tcp",
    security: "tls",
    port: 443,
  },
  {
    id: "vmess",
    protocol: "vmess",
    transport: "ws",
    security: "tls",
    port: 8443,
    fields: { ws_path: "/ws" },
  },
] as const satisfies readonly PresetDefinition[];
export type Preset = PresetDefinition & { id: (typeof presets)[number]["id"] };

export function compatibleKernel(
  preset: Preset,
  preferred: string,
  caps: KernelCapabilities[],
) {
  const supports = (cap: KernelCapabilities) =>
    (!preset.kernel || cap.type === preset.kernel) &&
    cap.protocols.some(
      (p) =>
        p.protocol === preset.protocol &&
        p.transports.some(
          (tr) =>
            tr.type === preset.transport &&
            tr.securities.includes(preset.security),
        ),
    );
  return (
    caps.find((cap) => cap.type === preferred && supports(cap)) ??
    caps.find(supports)
  );
}

export type Credential = "uuid" | "password" | "ss" | "reality";
export function credentialTypes(
  protocol: string,
  security: string,
  method: string,
): Credential[] {
  const result: Credential[] = [];
  if (["vless", "vmess", "tuic"].includes(protocol)) result.push("uuid");
  if (
    ["trojan", "anytls", "tuic", "hysteria2", "shadowsocks"].includes(protocol)
  )
    result.push(
      protocol === "shadowsocks" && method.startsWith("2022-")
        ? "ss"
        : "password",
    );
  if (security === "reality") result.push("reality");
  return result;
}
export async function freshCredential(
  type: Credential,
  method: string,
): Promise<Record<string, string>> {
  if (type === "reality") {
    const keys = await api<{
      private_key: string;
      public_key: string;
      short_id: string;
    }>("crypto/reality-keypair", "POST");
    return {
      reality_private_key: keys.private_key,
      reality_public_key: keys.public_key,
      reality_short_ids: keys.short_id,
    };
  }
  if (type === "ss") {
    const { key } = await api<{ key: string }>("crypto/ss2022-key", "POST", {
      method,
    });
    return { server_password: key };
  }
  const { uuid } = await api<{ uuid: string }>("crypto/uuid", "POST");
  return type === "uuid"
    ? { default_uuid: uuid }
    : { server_password: uuid.replaceAll("-", "") };
}
