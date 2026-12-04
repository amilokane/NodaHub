import type { LucideIcon } from "lucide-react";
import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { Card } from "../../components/ui";

export type Metric = "total" | "download" | "upload";
export type Traffic = { upload: number; download: number };
export const directions = ["download", "upload"] as const;
export const colors = {
  download: "var(--chart-1)",
  upload: "var(--chart-2)",
  total: "var(--chart-3)",
};
export const axis = {
  axisLine: false,
  tickLine: false,
  tickMargin: 7,
  tick: { fontSize: 11, fill: "var(--muted-foreground)" },
};
export const grid = { strokeDasharray: "3 4", stroke: "var(--border)" };
export const barCursor = { fill: "var(--muted)", fillOpacity: 0.55 };

export function metricValue(row: Traffic, metric: Metric) {
  return metric === "total" ? row.upload + row.download : row[metric];
}

export function shortName(name: string) {
  const chars = Array.from(name);
  return chars.length > 9 ? `${chars.slice(0, 8).join("")}…` : name;
}

export function MetricSwitch({
  value,
  onChange,
  label,
}: {
  value: Metric;
  onChange: (value: Metric) => void;
  label: string;
}) {
  const { t } = useTranslation();
  return (
    <fieldset className="chartSwitch" aria-label={label}>
      {(["total", ...directions] as const).map((metric) => (
        <button
          type="button"
          key={metric}
          aria-pressed={value === metric}
          onClick={() => onChange(metric)}
        >
          {t(`charts.${metric}`)}
        </button>
      ))}
    </fieldset>
  );
}

export function LegendDot({ color }: { color: string }) {
  return <span className="chartDot" style={{ backgroundColor: color }} />;
}

export function ChartFrame({
  title,
  caption,
  icon: Icon,
  actions,
  empty,
  status,
  children,
}: {
  title: string;
  caption?: string;
  icon: LucideIcon;
  actions?: ReactNode;
  empty?: string;
  status?: ReactNode;
  children: ReactNode;
}) {
  return (
    <Card className="dashChart" aria-label={title}>
      <header className="dashChartHeader">
        <div>
          <h2>
            <Icon size={15} aria-hidden="true" />
            {title}
          </h2>
          {caption && <p>{caption}</p>}
        </div>
        {actions}
      </header>
      {status || empty ? (
        <div className="chartPlaceholder">
          <Icon size={17} aria-hidden="true" />
          {status || empty}
        </div>
      ) : (
        <div className="dashPlot">{children}</div>
      )}
    </Card>
  );
}

type Detail = { label: string; value: string; color?: string };
export function ChartTip({ title, rows }: { title: string; rows: Detail[] }) {
  return (
    <div className="dashTip">
      <strong>{title}</strong>
      <dl>
        {rows.map(({ label, value, color }) => (
          <div key={label}>
            <dt>
              {color && <LegendDot color={color} />}
              {label}
            </dt>
            <dd>{value}</dd>
          </div>
        ))}
      </dl>
    </div>
  );
}

export function TrafficTip({
  title,
  row,
  metric = "total",
}: { title: string; row: Traffic; metric?: Metric }) {
  const { t, i18n } = useTranslation();
  const keys =
    metric === "total" ? [...directions, "total" as const] : [metric];
  return (
    <ChartTip
      title={title}
      rows={keys.map((key) => ({
        label: t(`charts.${key}`),
        color: colors[key],
        value: t("exactBytes", {
          n: metricValue(row, key).toLocaleString(i18n.language),
        }),
      }))}
    />
  );
}
