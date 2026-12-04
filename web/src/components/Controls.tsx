import { Languages, Monitor, Moon, Sun } from "lucide-react";
import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";

export const themes = ["system", "light", "dark"] as const;
const themeIcons = { system: Monitor, light: Sun, dark: Moon };

export function Controls() {
  const { t, i18n } = useTranslation();
  const [theme, setTheme] = useState(
    () =>
      themes.find((value) => value === localStorage.getItem("theme")) ??
      "system",
  );
  const language = i18n.resolvedLanguage === "en-US" ? "en-US" : "zh-CN";
  const ThemeIcon = themeIcons[theme];
  const languageLabel = t("currentLanguage", {
    value: t(language === "zh-CN" ? "zh" : "en"),
  });
  const themeLabel = t("currentTheme", { value: t(theme) });

  useEffect(() => {
    const system = matchMedia("(prefers-color-scheme: dark)");
    const apply = () => {
      document.documentElement.classList.toggle(
        "dark",
        theme === "dark" || (theme === "system" && system.matches),
      );
    };
    apply();
    system.addEventListener("change", apply);
    return () => system.removeEventListener("change", apply);
  }, [theme]);

  return (
    <div className="controls">
      <span className="preferencePicker" title={languageLabel}>
        <Languages size={16} aria-hidden="true" />
        <select
          aria-label={t("language")}
          value={language}
          onChange={(e) => void i18n.changeLanguage(e.target.value)}
        >
          <option value="zh-CN">{t("zh")}</option>
          <option value="en-US">{t("en")}</option>
        </select>
      </span>
      <span className="preferencePicker" title={themeLabel}>
        <ThemeIcon size={16} aria-hidden="true" />
        <select
          aria-label={t("theme")}
          value={theme}
          onChange={(e) => {
            const next = themes.find((value) => value === e.target.value);
            if (!next) return;
            localStorage.setItem("theme", next);
            setTheme(next);
          }}
        >
          {themes.map((value) => (
            <option key={value} value={value}>
              {t(value)}
            </option>
          ))}
        </select>
      </span>
    </div>
  );
}
