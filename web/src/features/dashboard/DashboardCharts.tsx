import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import type { Node, TrafficSummary } from "../../api";
import { ExpiryCard, LiveLoadCard } from "./HostCharts";
import { ProtocolCard, TrendCard, UsageCard } from "./TrafficCharts";
import "./charts.css";

export function DashboardCharts({
  nodes,
  summary,
  range,
  status,
}: {
  nodes: Node[];
  summary?: TrafficSummary;
  range: TrafficSummary["range"];
  status?: ReactNode;
}) {
  const { t } = useTranslation();
  const trafficStatus =
    status && (typeof status === "string" ? status : t("charts.unavailable"));
  return (
    <>
      <div className="dashChartPair trendPair">
        <TrendCard
          range={range}
          series={summary?.series ?? []}
          status={status}
        />
        <ExpiryCard nodes={nodes} />
      </div>
      <div className="dashChartPair">
        <UsageCard
          kind="hosts"
          rows={(summary?.by_node ?? []).map((row) => ({
            ...row,
            name: row.node_name || t("charts.hostId", { id: row.node_id }),
          }))}
          status={trafficStatus}
        />
        <UsageCard
          kind="users"
          rows={(summary?.by_user ?? []).map((row) => ({
            ...row,
            name: row.username || t("charts.userId", { id: row.user_id }),
          }))}
          status={trafficStatus}
        />
      </div>
      <div className="dashChartPair">
        <ProtocolCard
          rows={summary?.by_protocol ?? []}
          status={trafficStatus}
        />
        <LiveLoadCard nodes={nodes} />
      </div>
    </>
  );
}
