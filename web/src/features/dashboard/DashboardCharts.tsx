import type { ReactNode } from "react";
import type { Dashboard, LatencyTarget, TrafficSummary } from "../../api";
import { HostMatrixCard } from "./OverviewHosts";
import {
  HealthEventsCard,
  type HealthTab,
  UsageAuditCard,
} from "./OverviewLists";
import { ObservatoryCard, TopologyProtocolCard } from "./TrafficCharts";
import type { Todo } from "./health";
import "./charts.css";

export function DashboardCharts({
  data,
  summary,
  range,
  status,
  targets,
  todos,
  tab,
  setTab,
  healthStatus,
}: {
  data: Dashboard;
  summary?: TrafficSummary;
  range: TrafficSummary["range"];
  status?: ReactNode;
  targets: LatencyTarget[];
  todos: Todo[];
  tab: HealthTab;
  setTab: (tab: HealthTab) => void;
  healthStatus?: ReactNode;
}) {
  return (
    <>
      <div className="bentoSplit">
        <ObservatoryCard summary={summary} range={range} status={status} />
        <TopologyProtocolCard data={data} summary={summary} status={status} />
      </div>
      <HostMatrixCard nodes={data.nodes ?? []} targets={targets} />
      <div className="bentoSplit">
        <UsageAuditCard data={data} summary={summary} status={status} />
        <HealthEventsCard
          data={data}
          todos={todos}
          tab={tab}
          setTab={setTab}
          healthStatus={healthStatus}
        />
      </div>
    </>
  );
}
