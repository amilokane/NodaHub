import type { TFunction } from "i18next";

export const MULTI_IP_ALERT_THRESHOLD = 3;

// Branded clients can also include their underlying engine in the UA.
const clientPatterns = [
  [/flclash/i, "flclash"],
  [/bettbox/i, "bettbox"],
  [/clash[\s/-]*verge/i, "clashVerge"],
  [/shadowrocket/i, "shadowrocket"],
  [/egern/i, "egern"],
  [/surge/i, "surge"],
  [/loon/i, "loon"],
  [/clash/i, "clash"],
  [/sing[- ]?box/i, "singbox"],
  [/mihomo/i, "mihomo"],
] as const;

export function detectClientLabel(
  userAgent: string | undefined,
  t: TFunction,
): string {
  const agent = userAgent?.trim() ?? "";
  const client = clientPatterns.find(([pattern]) => pattern.test(agent));
  return client
    ? t(`dashboard.clients.${client[1]}`)
    : (agent.match(/^[\w.-]+/)?.[0] ?? t("dashboard.unknownClient"));
}
