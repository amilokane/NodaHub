import { useQuery } from "@tanstack/react-query";
import { useMemo, useState } from "react";
import { useTranslation } from "react-i18next";
import {
  CartesianGrid,
  Legend,
  Line,
  LineChart,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from "recharts";
import {
  type LatencyHistory,
  type LatencyHistoryPoint,
  type LatencyHistorySeries,
  type Node,
  api,
} from "../../api";
import { ErrorState } from "../../components/common";
import { Dialog, Skeleton } from "../../components/ui";
import { ChartTip, axis, grid } from "../dashboard/ChartFrame";
import "../dashboard/charts.css";
import { resultText } from "./latencyModel";
import { targetDisplayName } from "./presets";
import "./latency.css";

type Row = {
  ts: number;
  samples: (LatencyHistoryPoint | undefined)[];
  values: (number | null)[];
};

function historyRows(series: LatencyHistorySeries[]) {
  const byTime = new Map<number, Row>();
  for (const [index, target] of series.entries()) {
    for (const point of target.points) {
      const row: Row = byTime.get(point.ts) ?? {
        ts: point.ts * 1000,
        samples: [],
        values: [],
      };
      row.samples[index] = point;
      row.values[index] = point.ok ? point.latency_ms : null;
      byTime.set(point.ts, row);
    }
  }
  return Array.from(byTime.values()).sort((a, b) => a.ts - b.ts);
}

const color = (index: number) => `var(--chart-${1 + (index % 5)})`;
const dashPatterns = [undefined, "6 3", "2 2", "8 3 2 3", "3 5", "9 4 4 4"];

export default function LatencyTrendModal({
  node,
  onClose,
}: { node: Node; onClose: () => void }) {
  const { t, i18n } = useTranslation();
  const [range, setRange] = useState<LatencyHistory["range"]>("24h");
  const history = useQuery({
    queryKey: ["latencyHistory", node.id, range],
    queryFn: () =>
      api<LatencyHistory>(`nodes/${node.id}/latency/history?range=${range}`),
  });
  const series = history.data?.series;
  const data = useMemo(() => historyRows(series ?? []), [series]);
  const date = new Intl.DateTimeFormat(i18n.language, {
    dateStyle: "short",
    timeStyle: "medium",
  });
  const ticks = new Intl.DateTimeFormat(
    i18n.language,
    range === "24h"
      ? { hour: "2-digit", minute: "2-digit" }
      : { month: "short", day: "numeric" },
  );
  return (
    <Dialog title={t("latencyUI.trend")} onClose={onClose}>
      <div className="latencyTrend">
        <header>
          <strong className="latencyHostName">{node.name}</strong>
          <fieldset className="segmented" aria-label={t("latencyUI.range")}>
            {(["24h", "7d"] as const).map((period) => (
              <button
                key={period}
                type="button"
                aria-pressed={range === period}
                onClick={() => setRange(period)}
              >
                {t(period)}
              </button>
            ))}
          </fieldset>
        </header>
        {history.error ? (
          <ErrorState error={history.error} retry={history.refetch} />
        ) : history.isPending ? (
          <Skeleton />
        ) : !series || !data.length ? (
          <p className="latencyTrendEmpty">{t("latencyUI.emptyHistory")}</p>
        ) : (
          <div className="latencyPlot">
            <ResponsiveContainer width="100%" height="100%" minWidth={0}>
              <LineChart
                data={data}
                margin={{ top: 12, right: 16, bottom: 8, left: 0 }}
                title={t("latencyUI.trend")}
              >
                <CartesianGrid {...grid} vertical={false} />
                <XAxis
                  {...axis}
                  dataKey="ts"
                  type="number"
                  scale="time"
                  domain={["dataMin", "dataMax"]}
                  tickFormatter={(value) => ticks.format(value)}
                  minTickGap={32}
                />
                <YAxis
                  {...axis}
                  tickFormatter={(value) => t("latencyUI.ms", { value })}
                  width={65}
                />
                <Tooltip
                  filterNull={false}
                  content={({ active, payload }) => {
                    const row: Row | undefined = payload?.[0]?.payload;
                    if (!active || !row) return null;
                    return (
                      <ChartTip
                        title={date.format(row.ts)}
                        rows={series.map((target, i) => {
                          const point = row.samples[i];
                          return {
                            label: targetDisplayName(target.name, t),
                            color: color(i),
                            value: point
                              ? t("latencyUI.sample", {
                                  result: resultText(t, point),
                                  loss: t("latencyUI.loss", {
                                    value: point.loss_pct.toLocaleString(
                                      i18n.language,
                                    ),
                                  }),
                                })
                              : t("hostsUI.unknown"),
                          };
                        })}
                      />
                    );
                  }}
                />
                <Legend
                  position="bottom"
                  iconType="line"
                  iconSize={14}
                  wrapperStyle={{
                    fontSize: 12,
                    maxHeight: 72,
                    overflowY: "auto",
                  }}
                  labelStyle={{ color: "var(--foreground)" }}
                />
                {series.map((target, i) => (
                  <Line
                    key={target.name}
                    name={targetDisplayName(target.name, t)}
                    dataKey={`values[${i}]`}
                    stroke={color(i)}
                    strokeDasharray={dashPatterns[Math.floor(i / 5)]}
                    strokeWidth={2}
                    dot={data.length < 40 ? { r: 2 } : false}
                    activeDot={{ r: 4 }}
                    isAnimationActive={false}
                  />
                ))}
              </LineChart>
            </ResponsiveContainer>
          </div>
        )}
      </div>
    </Dialog>
  );
}
