import { Moon, Sun } from "lucide-react";
import { useTranslation } from "react-i18next";
import { toggleThemePreference, useResolvedDarkTheme } from "../theme";

export const themes = ["system", "light", "dark"] as const;

export function Controls({ defaultTheme }: { defaultTheme?: string }) {
  const { t, i18n } = useTranslation();
  const english = i18n.resolvedLanguage === "en-US";
  const languageLabel = t("sidebarUI.switchLanguage", {
    language: t(english ? "zh" : "en"),
  });
  const dark = useResolvedDarkTheme(defaultTheme);
  const themeLabel = t("sidebarUI.switchTheme", {
    theme: t(dark ? "light" : "dark"),
  });
  const ThemeIcon = dark ? Sun : Moon;

  return (
    <div className="controls">
      <button
        type="button"
        className="shellIcon"
        title={themeLabel}
        aria-label={themeLabel}
        onClick={() => toggleThemePreference(dark)}
      >
        <ThemeIcon size={16} strokeWidth={1.75} aria-hidden="true" />
      </button>
      <button
        type="button"
        className="shellIcon"
        title={languageLabel}
        aria-label={languageLabel}
        onClick={() => void i18n.changeLanguage(english ? "zh-CN" : "en-US")}
      >
        {english ? "中" : "EN"}
      </button>
    </div>
  );
}
