import type { TFunction } from "i18next";
import type { Key } from "../../i18n";

const stackLabels: Record<string, Key> = {
  tcp: "management.tcp",
  udp: "management.udp",
  ws: "management.ws",
  grpc: "management.grpc",
  xhttp: "management.xhttp",
  tls: "management.tls",
  reality: "management.reality",
  "xtls-rprx-vision": "management.vision",
  none: "management.none",
  singbox: "singbox",
  xray: "management.xray",
  vless: "vless",
  vmess: "vmess",
  anytls: "anytls",
  hysteria2: "hysteria2",
  trojan: "trojan",
  shadowsocks: "shadowsocks",
  tuic: "tuic",
};
export function stackLabel(value: string, t: TFunction) {
  return stackLabels[value]
    ? t(stackLabels[value])
    : t("management.raw", { value });
}
