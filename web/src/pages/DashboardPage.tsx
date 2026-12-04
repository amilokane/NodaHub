import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router-dom";
import { type Dashboard, type TrafficSummary, useResource } from "../api";
import { ErrorState } from "../components/common";
import { Button, Skeleton } from "../components/ui";
import { DashboardCharts } from "../features/dashboard/DashboardCharts";
import { OverviewLists } from "../features/dashboard/OverviewLists";
import { OverviewStats } from "../features/dashboard/OverviewStats";
import "../features/dashboard/overview.css";

export default function DashboardPage() {
  const { t } = useTranslation();
  const [range, setRange] = useState<TrafficSummary["range"]>("24h");
  const dashboard = useResource<Dashboard>("dashboard", 10000);
  const traffic = useResource<TrafficSummary>(
    `traffic/summary?range=${range}`,
    60000,
  );
  const data = dashboard.data;

  const trafficStatus = traffic.data ? undefined : traffic.error ? (
    <>
      <span role="alert">{traffic.error.message}</span>
      <Button onClick={() => traffic.refetch()}>{t("retry")}</Button>
    </>
  ) : (
    t("loading")
  );

  return (
    <div className="overview">
      <header className="overviewHeader">
        <div>
          <h1>{t("home")}</h1>
          <p>{t("homeDesc")}</p>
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
                {t(value === "all" ? "dashboard.allTime" : value)}
              </button>
            ))}
          </fieldset>
          <Link to="/hosts" className="btn primary">
            {t("manage")}
          </Link>
        </div>
      </header>
      {data ? (
        <>
          <OverviewStats data={data} />
          <DashboardCharts
            nodes={data.nodes ?? []}
            summary={traffic.data}
            range={range}
            status={trafficStatus}
          />
          <OverviewLists
            nodes={data.nodes ?? []}
            users={data.top_users ?? []}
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
