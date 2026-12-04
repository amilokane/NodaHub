import { CalendarClock, Cpu } from "lucide-react";
import { useTranslation } from "react-i18next";
import {
  Bar,
  BarChart,
  CartesianGrid,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from "recharts";
import type { Node } from "../../api";
import {
  ChartFrame,
  ChartTip,
  LegendDot,
  axis,
  barCursor,
  colors,
  grid,
  shortName,
} from "./ChartFrame";

export function ExpiryCard({ nodes }: { nodes: Node[] }) {
  const { t, i18n } = useTranslation();
  const title = t("charts.expiry");
  const now = Date.now();
  const data = nodes
    .flatMap((node) => {
      const stamp = Date.parse(node.expire_at ?? "");
      if (!Number.isFinite(stamp)) return [];
      const days = Math.max(0, Math.ceil((stamp - now) / 86400000));
      const fill =
        days <= 7
          ? "var(--destructive)"
          : days <= 30
            ? "var(--warning)"
            : "var(--chart-2)";
      return [{ name: node.name, stamp, days, fill }];
    })
    .sort((a, b) => a.stamp - b.stamp)
    .slice(0, 5);
  const formatDays = (value: number) =>
    t("charts.days", { value: value.toLocaleString(i18n.language) });
  return (
    <ChartFrame
      title={title}
      icon={CalendarClock}
      caption={t("charts.expiryCaption")}
      empty={data.length ? undefined : t("charts.expiryEmpty")}
    >
      <ResponsiveContainer width="100%" height="100%" minWidth={0}>
        <BarChart
          data={data}
          layout="vertical"
          title={title}
          margin={{ top: 8, right: 14, left: 0, bottom: 0 }}
        >
          <CartesianGrid {...grid} horizontal={false} />
          <XAxis
            {...axis}
            type="number"
            allowDecimals={false}
            tickCount={4}
            minTickGap={10}
            tickFormatter={formatDays}
          />
          <YAxis
            {...axis}
            type="category"
            dataKey="name"
            tickFormatter={shortName}
            interval={0}
            width={74}
          />
          <Tooltip
            cursor={barCursor}
            content={({ active, payload }) => {
              const row: (typeof data)[number] | undefined =
                payload?.[0]?.payload;
              return active && row ? (
                <ChartTip
                  title={row.name}
                  rows={[
                    {
                      label: t("charts.remaining"),
                      value:
                        row.stamp <= now ? t("expired") : formatDays(row.days),
                      color: row.fill,
                    },
                    {
                      label: t("expire_at"),
                      value: new Date(row.stamp).toLocaleDateString(
                        i18n.language,
                      ),
                    },
                  ]}
                />
              ) : null;
            }}
          />
          <Bar
            dataKey="days"
            name={t("charts.remaining")}
            minPointSize={2}
            radius={[0, 4, 4, 0]}
            maxBarSize={18}
            isAnimationActive={false}
          />
        </BarChart>
      </ResponsiveContainer>
    </ChartFrame>
  );
}

export function LiveLoadCard({ nodes }: { nodes: Node[] }) {
  const { t, i18n } = useTranslation();
  const title = t("charts.load");
  const data = nodes
    .filter((node) => node.online)
    .map((node) => ({
      name: node.name,
      cpu: Math.min(100, Math.max(0, node.cpu_percent)),
      memory:
        node.mem_total > 0
          ? Math.min(100, (100 * node.mem_used) / node.mem_total)
          : null,
    }));
  const percent = (value: number) =>
    (value / 100).toLocaleString(i18n.language, {
      style: "percent",
      maximumFractionDigits: 1,
    });
  return (
    <ChartFrame
      title={title}
      icon={Cpu}
      caption={t("charts.loadCaption")}
      empty={data.length ? undefined : t("charts.loadEmpty")}
      actions={
        <div className="chartLegend">
          <span>
            <LegendDot color={colors.download} />
            {t("cpu")}
          </span>
          <span>
            <LegendDot color={colors.upload} />
            {t("memory")}
          </span>
        </div>
      }
    >
      <div className="loadPlotScroll">
        <div
          className="loadPlot"
          style={{ minWidth: Math.min(data.length * 44, 12000) }}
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
              <YAxis
                {...axis}
                domain={[0, 100]}
                ticks={[0, 25, 50, 75, 100]}
                tickFormatter={percent}
                width={45}
              />
              <Tooltip
                cursor={barCursor}
                content={({ active, payload }) => {
                  const row: (typeof data)[number] | undefined =
                    payload?.[0]?.payload;
                  return active && row ? (
                    <ChartTip
                      title={row.name}
                      rows={[
                        {
                          label: t("cpu"),
                          value: percent(row.cpu),
                          color: colors.download,
                        },
                        {
                          label: t("memory"),
                          value:
                            row.memory === null
                              ? t("charts.unreported")
                              : percent(row.memory),
                          color: colors.upload,
                        },
                      ]}
                    />
                  ) : null;
                }}
              />
              <Bar
                dataKey="cpu"
                name={t("cpu")}
                fill={colors.download}
                radius={[4, 4, 0, 0]}
                maxBarSize={22}
                isAnimationActive={false}
              />
              <Bar
                dataKey="memory"
                name={t("memory")}
                fill={colors.upload}
                radius={[4, 4, 0, 0]}
                maxBarSize={22}
                isAnimationActive={false}
              />
            </BarChart>
          </ResponsiveContainer>
        </div>
      </div>
    </ChartFrame>
  );
}
