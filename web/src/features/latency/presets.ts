import type { TFunction } from "i18next";
import type { LatencyTarget } from "../../api";

const cities = [
  ["bj", "北京"],
  ["sh", "上海"],
  ["gd", "广东"],
] as const;
const carriers = [
  ["ct", "电信"],
  ["cu", "联通"],
  ["cm", "移动"],
] as const;

const presets = cities.flatMap(([city, region]) =>
  carriers.map(([carrier, operator]) => ({
    city,
    carrier,
    target: {
      name: region + operator,
      host: `${city}-${carrier}-v4.ip.zstaticcdn.com`,
      port: 80,
      enabled: true,
    },
  })),
);

export const LATENCY_PRESETS: LatencyTarget[] = presets.map((p) => p.target);
export const RECOMMENDED_PRESET_NAMES = ["广东电信", "上海联通", "北京移动"];

export function targetDisplayName(name: string, t: TFunction) {
  const preset = presets.find((p) => p.target.name === name);
  if (!preset) return name;
  return t("latencySettings.presetName", {
    city: t(`latencySettings.city.${preset.city}`),
    carrier: t(`latencySettings.carrier.${preset.carrier}`),
  });
}
