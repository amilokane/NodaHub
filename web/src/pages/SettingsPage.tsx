import {
  Activity,
  Bell,
  DatabaseBackup,
  ShieldCheck,
  SlidersHorizontal,
} from "lucide-react";
import { useTranslation } from "react-i18next";
import { Link, Navigate, useSearchParams } from "react-router-dom";
import { type Settings, useResource } from "../api";
import { ErrorState } from "../components/common";
import { Badge, Skeleton } from "../components/ui";
import { LatencySettingsCard } from "../features/latency/LatencySettingsCard";
import { BackupSettingsTab } from "../features/settings/BackupSettingsTab";
import { GeneralSettingsTab } from "../features/settings/GeneralSettingsTab";
import { SecuritySettingsTab } from "../features/settings/SecuritySettingsTab";
import { TelegramSettingsTab } from "../features/settings/TelegramSettingsTab";
import "../features/hosts/hosts.css";
import "../features/settings/settings.css";

const tabs = [
  ["general", SlidersHorizontal],
  ["latency", Activity],
  ["notifications", Bell],
  ["backup", DatabaseBackup],
  ["security", ShieldCheck],
] as const;

export default function SettingsPage() {
  const { t } = useTranslation();
  const settings = useResource<Settings>("settings");
  const [params] = useSearchParams();
  const active = tabs.find(([key]) => key === params.get("tab"))?.[0];
  function search(tab: (typeof tabs)[number][0]) {
    const next = new URLSearchParams(params);
    next.set("tab", tab);
    return { search: next.toString() };
  }
  if (!active) return <Navigate replace to={search("general")} />;
  const data = settings.data;
  const version = data?.version.replace(/^v/i, "");
  return (
    <>
      <header className="hostPageHead settingsHead">
        <div>
          <h1>{t("settings")}</h1>
          <p>{t("settingsDesc")}</p>
        </div>
        {version && (
          <Badge
            className="settingsVersion"
            title={t("settingsUI.buildVersion", { version })}
          >
            {t("settingsUI.version", { version: version.split(/[-+]/)[0] })}
          </Badge>
        )}
      </header>
      <nav
        className="hostTabs settingsTabs"
        aria-label={t("settingsUI.navigation")}
      >
        {tabs.map(([tab, Icon]) => (
          <Link
            key={tab}
            to={search(tab)}
            aria-current={active === tab ? "page" : undefined}
          >
            <Icon size={15} aria-hidden="true" />
            {t(`settingsUI.tabs.${tab}`)}
          </Link>
        ))}
      </nav>
      <div className="settingsCanvas" data-tab={active}>
        {active === "backup" ? (
          <BackupSettingsTab />
        ) : active === "security" ? (
          <SecuritySettingsTab />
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
    </>
  );
}
