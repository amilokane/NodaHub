import type { NodeRouting, NodeUnlockConfig } from "../../api";
import type en from "../../locales/en-US.json";

export function routingDraft(routing: NodeRouting | null | undefined) {
  const u = routing?.unlock;
  return {
    block_bt: routing?.block_bt ?? false,
    block_private: routing?.block_private ?? false,
    block_cn_inbound: routing?.block_cn_inbound ?? false,
    relay_whitelist_only: routing?.relay_whitelist_only ?? false,
    allowed_source_cidrs: routing?.allowed_source_cidrs?.join("\n") ?? "",
    enabled: u?.enabled ?? false,
    type: u?.type || "socks5",
    mode: u?.mode || "rules",
    server: u?.server ?? "",
    port: u?.port?.toString() ?? "",
    username: u?.username ?? "",
    password: u?.password ?? "",
    wg_private_key: u?.wg_private_key ?? "",
    wg_peer_public_key: u?.wg_peer_public_key ?? "",
    wg_endpoint: u?.wg_endpoint ?? "",
    wg_local_addrs: u?.wg_local_addrs?.join("\n") ?? "",
    wg_reserved: u?.wg_reserved?.join(", ") ?? "",
    wg_mtu: u?.wg_mtu?.toString() ?? "",
    rule_presets: u?.rule_presets ?? [],
    custom_domains: u?.custom_domains?.join("\n") ?? "",
  };
}
export type RoutingDraft = ReturnType<typeof routingDraft>;

export function parseWireGuard(text: string): Partial<RoutingDraft> | null {
  const result: Partial<RoutingDraft> = {};
  let section = "";
  let peers = 0;
  for (const raw of text.split(/\r?\n/)) {
    const line = raw.split(/[#;]/, 1)[0].trim();
    if (line.startsWith("[")) {
      section = line.toLowerCase();
      if (section === "[peer]") peers++;
      continue;
    }
    const match = /^(\w+)\s*=\s*(.+)$/.exec(line);
    if (!match || (section === "[peer]" && peers > 1)) continue;
    const key = match[1].toLowerCase();
    const value = match[2].trim();
    if (!section || section === "[interface]") {
      if (key === "privatekey") result.wg_private_key = value;
      if (key === "address")
        result.wg_local_addrs = [result.wg_local_addrs, value]
          .filter(Boolean)
          .join("\n");
      if (key === "mtu") result.wg_mtu = value;
    }
    if (!section || section === "[peer]") {
      if (key === "publickey") result.wg_peer_public_key = value;
      if (key === "endpoint") result.wg_endpoint = value;
    }
  }
  return Object.keys(result).length ? result : null;
}

function validIP(value: string) {
  if (value.includes(":")) {
    if (!/^[\da-f:.]+$/i.test(value)) return false;
    return URL.canParse(`http://[${value}]/`);
  }
  const parts = value.split(".");
  return (
    parts.length === 4 &&
    parts.every(
      (part) => /^(?:0|[1-9]\d{0,2})$/.test(part) && Number(part) <= 255,
    )
  );
}
const dnsLabel = /^[a-z\d](?:[a-z\d-]{0,61}[a-z\d])?$/i;
const numericHost = /^(?:0x[\da-f]+|\d+)(?:\.(?:0x[\da-f]+|\d+))*$/i;
function validSuffix(value: string) {
  const dns = value.replace(/\.$/, "");
  return (
    dns.length <= 253 &&
    !numericHost.test(dns) &&
    dns.split(".").every((label) => dnsLabel.test(label))
  );
}
function validHost(value: string) {
  return validIP(value) || validSuffix(value);
}
function integerIn(value: string, min: number, max: number) {
  return /^\d+$/.test(value) && Number(value) >= min && Number(value) <= max;
}
function validKey(key: string) {
  if (!/^[A-Za-z0-9+/]{43}=$/.test(key)) return false;
  return btoa(atob(key)) === key;
}
function validEndpoint(value: string) {
  const match = /^(?:\[([^\]]+)\]|([^:[\]]+)):(\d+)$/.exec(value);
  return (
    !!match && validHost(match[1] ?? match[2]) && integerIn(match[3], 1, 65535)
  );
}
function validCIDR(value: string) {
  const match = /^([^/]+)\/(0|[1-9]\d*)$/.exec(value);
  return (
    !!match &&
    validIP(match[1]) &&
    integerIn(match[2], 0, match[1].includes(":") ? 128 : 32)
  );
}

function splitList(value: string, separator: RegExp) {
  return value
    .split(separator)
    .map((v) => v.trim())
    .filter(Boolean);
}

type ValidationErrors = Partial<
  Record<keyof RoutingDraft, keyof typeof en.routingCard>
>;

export function routingPayload(draft: RoutingDraft): {
  routing: NodeRouting;
  errors: ValidationErrors;
} {
  const errors: ValidationErrors = {};
  const unlock: NodeUnlockConfig = {
    enabled: draft.enabled,
    type: draft.type,
    mode: draft.mode,
  };
  const sources = splitList(draft.allowed_source_cidrs, /\n/);
  const routing: NodeRouting = {
    block_bt: draft.block_bt,
    block_private: draft.block_private,
    block_cn_inbound: draft.block_cn_inbound,
    relay_whitelist_only: draft.relay_whitelist_only,
    allowed_source_cidrs: sources,
    unlock,
  };
  if (draft.type === "wireguard") {
    unlock.wg_private_key = draft.wg_private_key.trim();
    unlock.wg_peer_public_key = draft.wg_peer_public_key.trim();
    unlock.wg_endpoint = draft.wg_endpoint.trim();
    unlock.wg_local_addrs = splitList(draft.wg_local_addrs, /[,\n]/);
    if (!validKey(unlock.wg_private_key))
      errors.wg_private_key = "invalidPrivateKey";
    if (!validKey(unlock.wg_peer_public_key))
      errors.wg_peer_public_key = "invalidPublicKey";
    if (!validEndpoint(unlock.wg_endpoint))
      errors.wg_endpoint = "invalidEndpoint";
    if (
      !unlock.wg_local_addrs.length ||
      !unlock.wg_local_addrs.every(validCIDR)
    )
      errors.wg_local_addrs = "invalidCIDR";
    if (draft.wg_reserved.trim()) {
      const parts = draft.wg_reserved.split(",").map((v) => v.trim());
      if (parts.length === 3 && parts.every((v) => integerIn(v, 0, 255)))
        unlock.wg_reserved = parts.map(Number);
      else errors.wg_reserved = "invalidReserved";
    }
    if (draft.wg_mtu.trim()) {
      if (integerIn(draft.wg_mtu, 576, 65535))
        unlock.wg_mtu = Number(draft.wg_mtu);
      else errors.wg_mtu = "invalidMTU";
    }
  } else {
    unlock.server = draft.server.trim();
    unlock.username = draft.username || undefined;
    unlock.password = draft.password || undefined;
    if (!validHost(unlock.server)) errors.server = "invalidHost";
    if (integerIn(draft.port, 1, 65535)) unlock.port = Number(draft.port);
    else errors.port = "invalidPort";
  }
  unlock.rule_presets = draft.rule_presets;
  const domains = splitList(draft.custom_domains, /\n/);
  unlock.custom_domains = [
    ...new Set(domains.map((v) => v.toLowerCase().replace(/\.$/, ""))),
  ];
  if (draft.mode === "rules") {
    if (!domains.every(validSuffix)) errors.custom_domains = "invalidDomains";
    else if (unlock.custom_domains.length > 200)
      errors.custom_domains = "tooManyDomains";
    else if (!unlock.custom_domains.length && !unlock.rule_presets.length)
      errors.custom_domains = "emptyRules";
  }
  const activeErrors: ValidationErrors = draft.enabled ? errors : {};
  if (sources.length > 64) {
    activeErrors.allowed_source_cidrs = "tooManySources";
  } else if (!sources.every((entry) => validIP(entry) || validCIDR(entry))) {
    activeErrors.allowed_source_cidrs = "invalidSource";
  }
  return { routing, errors: activeErrors };
}
