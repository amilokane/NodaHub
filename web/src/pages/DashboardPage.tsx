import { useMutation, useQuery } from "@tanstack/react-query";
import { Plus, UserPlus, Zap } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router-dom";
import { toast } from "sonner";
import {
  type Certificate,
  type Dashboard,
  type NodeLatency,
  type Settings,
  type TrafficSummary,
  type User,
  api,
  client,
  useResource,
} from "../api";
import { ErrorState } from "../components/common";
import { Button, Skeleton } from "../components/ui";
import { DashboardCharts } from "../features/dashboard/DashboardCharts";
import {
  IncidentBanner,
  OnboardingBanner,
} from "../features/dashboard/OverviewBanners";
import type { HealthTab } from "../features/dashboard/OverviewLists";
import { OverviewStats } from "../features/dashboard/OverviewStats";
import { dashboardTodos } from "../features/dashboard/health";
import "../features/dashboard/overview.css";

export default function DashboardPage() {
  const { t } = useTranslation();
  const [range, setRange] = useState<TrafficSummary["range"]>("24h");
  const [tab, setTab] = useState<HealthTab>("todos");
  const dashboard = useResource<Dashboard>("dashboard", 5000);
  const settings = useResource<Settings>("settings");
  const traffic = useResource<TrafficSummary>(
    `traffic/summary?range=${range}`,
    60000,
  );
  const data = dashboard.data;
  const needsUsers =
    (data?.users_expiring_14d ?? 0) > 0 || (data?.users_exhausted ?? 0) > 0;
  const needsCerts =
    (data?.certs_failed ?? 0) > 0 || (data?.certs_expiring_14d ?? 0) > 0;
  const users = useQuery({
    queryKey: ["users"],
    queryFn: () => api<User[]>("users"),
    enabled: needsUsers,
    refetchInterval: 10000,
  });
  const certs = useQuery({
    queryKey: ["certificates"],
    queryFn: () => api<Certificate[]>("certificates"),
    enabled: needsCerts,
    refetchInterval: 10000,
  });

  const probeAll = useMutation({
    mutationFn: async () => {
      const online = (data?.nodes ?? []).filter(
        (n) => n.enabled && n.online && n.latency_targets?.points.length !== 0,
      );
      if (!online.length) return 0;
      const settled = await Promise.allSettled(
        online.map((n) => api<NodeLatency>(`nodes/${n.id}/probe`, "POST")),
      );
      return settled.filter((r) => r.status === "fulfilled").length;
    },
    onSuccess: async (probed) => {
      await Promise.all([
        client.invalidateQueries({ queryKey: ["dashboard"] }),
        client.invalidateQueries({ queryKey: ["nodes"] }),
      ]);
      toast.success(
        probed > 0
          ? t("dashboard.probeAllDone", { count: probed })
          : t("dashboard.probeAllEmpty"),
      );
    },
    onError: (err) => toast.error(err.message),
  });

  const todos = dashboardTodos(
    data?.nodes ?? [],
    needsUsers ? (users.data ?? []) : [],
    needsCerts ? (certs.data ?? []) : [],
    data?.relays ?? [],
    t,
  );
  const missing = [users, certs].filter(
    (query) => query.isEnabled && !query.data,
  );
  const missingError = missing.find((query) => query.error);
  const healthStatus = missingError?.error ? (
    <>
      <span role="alert">{missingError.error.message}</span>
      <Button className="sm" onClick={() => missingError.refetch()}>
        {t("retry")}
      </Button>
    </>
  ) : missing.length ? (
    t("loading")
  ) : undefined;
  const syncPaused = dashboard.isError || dashboard.fetchStatus === "paused";
  const summary = traffic.data;
  const trafficStatus = summary ? undefined : traffic.error ? (
    <>
      <span role="alert">{traffic.error.message}</span>
      <Button className="sm" onClick={() => traffic.refetch()}>
        {t("retry")}
      </Button>
    </>
  ) : (
    t("loading")
  );

  function showTodos() {
    setTab("todos");
    requestAnimationFrame(() => {
      const panel = document.getElementById("overview-activity");
      panel?.focus({ preventScroll: true });
      panel?.scrollIntoView({
        block: "center",
        behavior: window.matchMedia("(prefers-reduced-motion: reduce)").matches
          ? "instant"
          : "smooth",
      });
    });
  }

  const onlineProbingCount = (data?.nodes ?? []).filter(
    (n) => n.enabled && n.online && n.latency_targets?.points.length !== 0,
  ).length;

  return (
    <div className="overview">
      <header className="overviewHeader">
        <div className="overviewTitle">
          <h1>{t("home")}</h1>
          {data &&
            (healthStatus || todos.length ? (
              <button
                className="clusterState"
                type="button"
                data-tone={
                  todos.some((todo) => todo.critical) ? "critical" : "warning"
                }
                aria-controls="overview-activity"
                onClick={showTodos}
              >
                <i className="overviewDot" />
                {healthStatus
                  ? t("dashboard.healthPending")
                  : t("dashboard.needsAttention", { count: todos.length })}
              </button>
            ) : (
              <span className="clusterState" data-tone="healthy">
                <i className="overviewDot" />
                {t("dashboard.systemHealthy")}
              </span>
            ))}
          <span
            className="overviewSync"
            data-state={syncPaused ? "paused" : data ? "live" : "pending"}
            title={t("dashboard.refreshHint")}
          >
            {t(
              syncPaused
                ? "dashboard.refreshPaused"
                : data
                  ? "dashboard.live"
                  : "loading",
            )}
          </span>
        </div>

        <div className="overviewActions">
          <fieldset className="overviewRange" aria-label={t("dashboard.range")}>
            {(["24h", "7d", "30d", "all"] as const).map((value) => (
              <button
                key={value}
                type="button"
                aria-pressed={range === value}
                onClick={() => setRange(value)}
              >
                {t(`dashboard.ranges.${value}`)}
              </button>
            ))}
          </fieldset>
          {onlineProbingCount > 0 && (
            <Button
              className="sm"
              disabled={probeAll.isPending}
              onClick={() => probeAll.mutate()}
            >
              <Zap size={13} aria-hidden="true" />
              {t(
                probeAll.isPending ? "latencyUI.probing" : "dashboard.probeAll",
              )}
            </Button>
          )}
          <Link className="btn sm overviewQuickUser" to="/users?create=1">
            <UserPlus size={13} aria-hidden="true" />
            {t("newUser")}
          </Link>
          <Link className="btn primary sm addHost" to="/hosts?create=1">
            <Plus size={14} aria-hidden="true" />
            {t("dashboard.addHost")}
          </Link>
        </div>
      </header>

      {data ? (
        <>
          <OnboardingBanner data={data} />
          <IncidentBanner todos={todos} onViewAll={showTodos} />
          <OverviewStats data={data} summary={summary} range={range} />
          <DashboardCharts
            data={data}
            summary={summary}
            range={range}
            status={trafficStatus}
            targets={settings.data?.latency_targets ?? []}
            todos={todos}
            tab={tab}
            setTab={setTab}
            healthStatus={healthStatus}
          />
        </>
      ) : dashboard.error ? (
        <ErrorState error={dashboard.error} retry={dashboard.refetch} />
      ) : (
        <Skeleton />
      )}
    </div>
  );
}
