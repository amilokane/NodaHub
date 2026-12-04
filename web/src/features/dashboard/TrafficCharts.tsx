import { Activity, ChartColumn, ChartPie, Users } from "lucide-react";
import { type ReactNode, useId, useMemo, useState } from "react";
import { useTranslation } from "react-i18next";
import {
  Area,
  AreaChart,
  Bar,
  BarChart,
  CartesianGrid,
  Pie,
  PieChart,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from "recharts";
import { type TrafficPoint, type TrafficSummary, bytes } from "../../api";
import {
  ChartFrame,
  ChartTip,
  LegendDot,
  type Metric,
  MetricSwitch,
  type Traffic,
  TrafficTip,
  axis,
  barCursor,
  colors,
  directions,
  grid,
  metricValue,
  shortName,
} from "./ChartFrame";

type Range = TrafficSummary["range"];
const hour = 3600;
const day = 24 * hour;

function trendBuckets(series: TrafficPoint[], step: number) {
  if (!series.length) return [];
  const first = series[0].hour;
  const last = series[series.length - 1].hour;
  const bucket = (time: number) => Math.floor(time / step) * step;
  const buckets = new Map<number, TrafficPoint>();
  for (let time = bucket(first); time <= last; time += step) {
    buckets.set(time, { hour: time, upload: 0, download: 0 });
  }
  for (const point of series) {
    const row = buckets.get(bucket(point.hour));
    if (row) {
      row.download += point.download;
      row.upload += point.upload;
    }
  }
  return Array.from(buckets.values());
}

export function TrendCard({
  series,
  range,
  status,
}: { series: TrafficPoint[]; range: Range; status?: ReactNode }) {
  const { t, i18n } = useTranslation();
  const [metric, setMetric] = useState<Metric>("total");
  const id = useId();
  const hourly =
    range === "24h" ||
    (range === "all" &&
      series.length > 0 &&
      series[series.length - 1].hour - series[0].hour <= 3 * day);
  const data = useMemo(
    () => trendBuckets(series, hourly ? hour : day),
    [series, hourly],
  );
  const multipleYears =
    data.length > 0 &&
    new Date(data[0].hour * 1000).getUTCFullYear() !==
      new Date(data[data.length - 1].hour * 1000).getUTCFullYear();
  const tickDate = new Intl.DateTimeFormat(
    i18n.language,
    hourly
      ? { hour: "2-digit", minute: "2-digit", hour12: false }
      : {
          month: "short",
          day: "numeric",
          year: multipleYears ? "2-digit" : undefined,
          timeZone: "UTC",
        },
  );
  const fullDate = new Intl.DateTimeFormat(i18n.language, {
    dateStyle: "medium",
    timeStyle: hourly ? "short" : undefined,
    timeZone: hourly ? undefined : "UTC",
  });
  const visible = directions.filter(
    (key) => metric === "total" || key === metric,
  );
  const title = t("charts.trend");
  return (
    <ChartFrame
      title={title}
      icon={Activity}
      caption={t(hourly ? "charts.hourly" : "charts.daily")}
      empty={
        data.some((point) => metricValue(point, metric) > 0)
          ? undefined
          : t("trafficEmpty")
      }
      status={status}
      actions={
        <div className="chartActions">
          <div className="chartLegend">
            {visible.map((key) => (
              <span key={key}>
                <LegendDot color={colors[key]} />
                {t(`charts.${key}`)}
              </span>
            ))}
          </div>
          <MetricSwitch value={metric} onChange={setMetric} label={title} />
        </div>
      }
    >
      <ResponsiveContainer width="100%" height="100%" minWidth={0}>
        <AreaChart
          data={data}
          title={title}
          margin={{ top: 8, right: 12, bottom: 0, left: 0 }}
        >
          <defs>
            {directions.map((key) => (
              <linearGradient
                key={key}
                id={`${id}-${key}`}
                x1="0"
                y1="0"
                x2="0"
                y2="1"
              >
                <stop offset="0%" stopColor={colors[key]} stopOpacity={0.28} />
                <stop
                  offset="100%"
                  stopColor={colors[key]}
                  stopOpacity={0.015}
                />
              </linearGradient>
            ))}
          </defs>
          <CartesianGrid {...grid} vertical={false} />
          <XAxis
            {...axis}
            dataKey="hour"
            minTickGap={28}
            tickFormatter={(time) => tickDate.format(time * 1000)}
          />
          <YAxis {...axis} tickFormatter={bytes} width={60} tickCount={5} />
          <Tooltip
            cursor={{
              stroke: "var(--muted-foreground)",
              strokeDasharray: "3 3",
            }}
            content={({ active, payload }) => {
              const row: TrafficPoint | undefined = payload?.[0]?.payload;
              return active && row ? (
                <TrafficTip
                  title={fullDate.format(row.hour * 1000)}
                  row={row}
                  metric={metric}
                />
              ) : null;
            }}
          />
          {visible.map((key) => (
            <Area
              key={key}
              dataKey={key}
              name={t(`charts.${key}`)}
              type="monotone"
              fill={`url(#${id}-${key})`}
              stroke={colors[key]}
              strokeWidth={2}
              dot={data.length === 1}
              activeDot={{ r: 3.5 }}
              isAnimationActive={false}
            />
          ))}
        </AreaChart>
      </ResponsiveContainer>
    </ChartFrame>
  );
}

type UsageRow = Traffic & { name: string };
export function UsageCard({
  kind,
  rows,
  status,
}: {
  kind: "hosts" | "users";
  rows: UsageRow[];
  status?: ReactNode;
}) {
  const { t } = useTranslation();
  const [metric, setMetric] = useState<Metric>("total");
  const data = rows
    .map((row) => ({ ...row, value: metricValue(row, metric) }))
    .filter((row) => row.value > 0)
    .sort((a, b) => b.value - a.value)
    .slice(0, 8);
  const title = t(`charts.${kind}`);
  return (
    <ChartFrame
      title={title}
      icon={kind === "hosts" ? ChartColumn : Users}
      caption={t("charts.usageCaption")}
      empty={data.length ? undefined : t("trafficEmpty")}
      status={status}
      actions={
        <MetricSwitch value={metric} onChange={setMetric} label={title} />
      }
    >
      <ResponsiveContainer width="100%" height="100%" minWidth={0}>
        <BarChart
          data={data}
          title={title}
          margin={{ top: 8, right: 8, left: 0, bottom: 0 }}
        >
          <CartesianGrid {...grid} vertical={false} />
          <XAxis
            {...axis}
            dataKey="name"
            tickFormatter={shortName}
            minTickGap={12}
          />
          <YAxis {...axis} tickFormatter={bytes} width={60} tickCount={5} />
          <Tooltip
            cursor={barCursor}
            content={({ active, payload }) => {
              const row: UsageRow | undefined = payload?.[0]?.payload;
              return active && row ? (
                <TrafficTip title={row.name} row={row} />
              ) : null;
            }}
          />
          <Bar
            dataKey="value"
            name={t(`charts.${metric}`)}
            fill={colors[metric]}
            radius={[4, 4, 0, 0]}
            maxBarSize={36}
            isAnimationActive={false}
          />
        </BarChart>
      </ResponsiveContainer>
    </ChartFrame>
  );
}

export function ProtocolCard({
  rows,
  status,
}: { rows: TrafficSummary["by_protocol"]; status?: ReactNode }) {
  const { t, i18n } = useTranslation();
  const [metric, setMetric] = useState<Metric>("total");
  const data = rows
    .map((row, index) => ({
      ...row,
      value: metricValue(row, metric),
      fill: `var(--chart-${1 + (index % 5)})`,
    }))
    .filter((row) => row.value > 0)
    .sort((a, b) => b.value - a.value);
  const total = data.reduce((sum, row) => sum + row.value, 0);
  const share = (value: number) =>
    (value / total).toLocaleString(i18n.language, {
      style: "percent",
      maximumFractionDigits: 1,
    });
  const title = t("charts.protocol");
  return (
    <ChartFrame
      title={title}
      icon={ChartPie}
      caption={t("charts.protocolCaption")}
      empty={data.length ? undefined : t("charts.protocolEmpty")}
      status={status}
      actions={
        <MetricSwitch value={metric} onChange={setMetric} label={title} />
      }
    >
      <div className="protocolBreakdown">
        <ResponsiveContainer width="100%" height="100%" minWidth={0}>
          <PieChart title={title}>
            <Pie
              data={data}
              dataKey="value"
              nameKey="protocol"
              innerRadius="55%"
              outerRadius="86%"
              paddingAngle={data.length > 1 ? 2 : 0}
              stroke="var(--card)"
              isAnimationActive={false}
            />
            <Tooltip
              content={({ active, payload }) => {
                const row: (typeof data)[number] | undefined =
                  payload?.[0]?.payload;
                return active && row ? (
                  <ChartTip
                    title={`${row.protocol} · ${row.kernel_type}`}
                    rows={[
                      {
                        label: t(`charts.${metric}`),
                        value: bytes(row.value),
                        color: row.fill,
                      },
                      { label: t("charts.share"), value: share(row.value) },
                    ]}
                  />
                ) : null;
              }}
            />
          </PieChart>
        </ResponsiveContainer>
        <ul className="protocolLegend">
          {data.map((row) => (
            <li key={`${row.protocol}/${row.kernel_type}`}>
              <LegendDot color={row.fill} />
              <div>
                <strong title={row.protocol}>{row.protocol}</strong>
                <small>{row.kernel_type}</small>
              </div>
              <div className="protocolAmount">
                <strong>{bytes(row.value)}</strong>
                <small>{share(row.value)}</small>
              </div>
            </li>
          ))}
        </ul>
      </div>
    </ChartFrame>
  );
}
