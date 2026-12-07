import type { ReactNode } from "react";
import type { Dashboard, LatencyTarget, TrafficSummary } from "../../api";
import { HostMatrixCard } from "./OverviewHosts";
import { ObservatoryCard, TopologyProtocolCard } from "./TrafficCharts";
import "./charts.css";

export function DashboardCharts({
  data,
  summary,
  range,
  status,
  targets,
}: {
  data: Dashboard;
  summary?: TrafficSummary;
  range: TrafficSummary["range"];
  status?: ReactNode;
  targets: LatencyTarget[];
}) {
  return (
    <>
      <div className="bentoSplit">
        <ObservatoryCard summary={summary} range={range} status={status} />
        <TopologyProtocolCard data={data} summary={summary} status={status} />
      </div>
      <HostMatrixCard nodes={data.nodes ?? []} targets={targets} />
    </>
  );
}
