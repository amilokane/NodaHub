import {
  Activity,
  ArrowUpCircle,
  Bell,
  DatabaseBackup,
  ShieldCheck,
  SlidersHorizontal,
} from "lucide-react";
import { useEffect, useRef } from "react";
import { useTranslation } from "react-i18next";
import { Link, Navigate, useSearchParams } from "react-router-dom";
import { type Settings, useResource } from "../api";
import { ErrorState } from "../components/common";
import { Skeleton } from "../components/ui";
import { LatencySettingsCard } from "../features/latency/LatencySettingsCard";
import { BackupSettingsTab } from "../features/settings/BackupSettingsTab";
import { GeneralSettingsTab } from "../features/settings/GeneralSettingsTab";
import { SecuritySettingsTab } from "../features/settings/SecuritySettingsTab";
import { SystemUpdateTab } from "../features/settings/SystemUpdateTab";
import { TelegramSettingsTab } from "../features/settings/TelegramSettingsTab";
import "../features/settings/settings.css";

const tabs = [
  ["general", SlidersHorizontal],
  ["latency", Activity],
  ["notifications", Bell],
  ["backup", DatabaseBackup],
  ["security", ShieldCheck],
  ["update", ArrowUpCircle],
] as const;

export default function SettingsPage() {
  const { t } = useTranslation();
  const settings = useResource<Settings>("settings");
  const [params] = useSearchParams();
  const active = tabs.find(([key]) => key === params.get("tab"))?.[0];
  const activeLink = useRef<HTMLAnchorElement>(null);
  useEffect(() => {
    const link = activeLink.current;
    const nav = link?.parentElement;
    if (active && link && nav && nav.scrollWidth > nav.clientWidth) {
      link.scrollIntoView({ block: "nearest", inline: "nearest" });
    }
  }, [active]);
  function search(tab: (typeof tabs)[number][0]) {
    const next = new URLSearchParams(params);
    next.set("tab", tab);
    return { search: next.toString() };
  }
  if (!active) return <Navigate replace to={search("general")} />;
  const data = settings.data;
  return (
    <div className="settingsShell">
      <header className="settingsHead">
        <h1>{t("settings")}</h1>
        <p>{t("settingsDesc")}</p>
      </header>
      <nav className="settingsNav" aria-label={t("settingsUI.navigation")}>
        {tabs.map(([tab, Icon]) => (
          <Link
            key={tab}
            ref={active === tab ? activeLink : undefined}
            to={search(tab)}
            aria-current={active === tab ? "page" : undefined}
          >
            <Icon size={15} strokeWidth={1.75} aria-hidden="true" />
            {t(`settingsUI.tabs.${tab}`)}
          </Link>
        ))}
      </nav>
      <div className="settingsCanvas">
        {active === "backup" ? (
          <BackupSettingsTab />
        ) : active === "security" ? (
          <SecuritySettingsTab />
        ) : active === "update" ? (
          <SystemUpdateTab />
        ) : !data ? (
          settings.error ? (
            <ErrorState error={settings.error} retry={settings.refetch} />
          ) : (
            <Skeleton />
          )
        ) : active === "general" ? (
          <GeneralSettingsTab settings={data} />
        ) : active === "latency" ? (
          <LatencySettingsCard saved={data.latency_targets} />
        ) : (
          <TelegramSettingsTab settings={data} />
        )}
      </div>
    </div>
  );
}
