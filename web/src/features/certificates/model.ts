import type { Certificate } from "../../api";
import i18n from "../../i18n";
export const providers = ["acme", "self_signed", "manual"] as const;
export function expiry(c: Certificate) {
  const left = c.not_after * 1000 - Date.now();
  const days = Math.ceil(Math.abs(left) / 86400000);
  const date = new Date(c.not_after * 1000).toLocaleDateString(i18n.language);
  return {
    label: i18n.t(left <= 0 ? "expiredDays" : "remainingDays", { days, date }),
    tone: left <= 0 ? "danger" : days <= 30 ? "certWarning" : "online",
  };
}
