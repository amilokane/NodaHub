import { Moon, Sun } from "lucide-react";
import { useLayoutEffect, useState } from "react";
import { useTranslation } from "react-i18next";

export const themes = ["system", "light", "dark"] as const;

function isDarkTheme(defaultTheme?: string) {
  const theme = localStorage.getItem("theme") ?? defaultTheme;
  if (theme === "dark" || theme === "light") return theme === "dark";
  return matchMedia("(prefers-color-scheme: dark)").matches;
}

export function Controls({ defaultTheme }: { defaultTheme?: string }) {
  const { t, i18n } = useTranslation();
  const english = i18n.resolvedLanguage === "en-US";
  const languageLabel = t("sidebarUI.switchLanguage", {
    language: t(english ? "zh" : "en"),
  });
  const [dark, setDark] = useState(() => isDarkTheme(defaultTheme));
  const themeLabel = t("sidebarUI.switchTheme", {
    theme: t(dark ? "light" : "dark"),
  });
  const ThemeIcon = dark ? Sun : Moon;

  useLayoutEffect(() => {
    const media = matchMedia("(prefers-color-scheme: dark)");
    const apply = () => {
      const next = isDarkTheme(defaultTheme);
      document.documentElement.classList.toggle("dark", next);
      setDark(next);
    };
    const onStorage = (event: StorageEvent) => {
      if (event.key === "theme" || event.key === null) apply();
    };
    apply();
    media.addEventListener("change", apply);
    window.addEventListener("storage", onStorage);
    return () => {
      media.removeEventListener("change", apply);
      window.removeEventListener("storage", onStorage);
    };
  }, [defaultTheme]);

  function toggleTheme() {
    const oldValue = localStorage.getItem("theme");
    const next = dark ? "light" : "dark";
    localStorage.setItem("theme", next);
    window.dispatchEvent(
      new StorageEvent("storage", {
        key: "theme",
        oldValue,
        newValue: next,
        storageArea: localStorage,
        url: location.href,
      }),
    );
  }

  return (
    <div className="controls">
      <button
        type="button"
        className="shellIcon"
        title={themeLabel}
        aria-label={themeLabel}
        onClick={toggleTheme}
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
