import {
  Activity,
  ArrowDown,
  ArrowUp,
  CalendarClock,
  Cpu,
  Gauge,
} from "lucide-react";
import { useTranslation } from "react-i18next";
import { type Node, bytes } from "../../api";
import { TrafficBar } from "../../components/common";
import { Badge } from "../../components/ui";
import { formatRate } from "../dashboard/OverviewStats";

function HostResources({ node }: { node: Node }) {
  const { t, i18n } = useTranslation();
  const percent = new Intl.NumberFormat(i18n.language, {
    style: "percent",
    maximumFractionDigits: 1,
  });
  const metrics = [
    { key: "cpu", used: node.cpu_percent, total: 100 },
    { key: "memory", used: node.mem_used, total: node.mem_total },
    { key: "disk", used: node.disk_used, total: node.disk_total },
  ] as const;
  return (
    <div className="detailResources">
      {metrics.map(({ key, used, total }) => {
        const known = total > 0 && Number.isFinite(used);
        return (
          <div className="detailResource" key={key}>
            <span>{t(key)}</span>
            {known ? (
              <TrafficBar label={t(key)} value={used} max={total} size="sm" />
            ) : (
              <span />
            )}
            <strong>
              {known ? percent.format(used / total) : t("hostsUI.unknown")}
            </strong>
            {known && key !== "cpu" && (
              <small>
                {bytes(used)} / {bytes(total)}
              </small>
            )}
          </div>
        );
      })}
    </div>
  );
}

function HostExpiry({ expires }: { expires: Node["expire_at"] }) {
  const { t, i18n } = useTranslation();
  const stamp = Date.parse(expires ?? "");
  if (!Number.isFinite(stamp)) return <small>{t("never")}</small>;
  const remaining = stamp - Date.now();
  const days = Math.ceil(Math.abs(remaining) / 86_400_000);
  const date = new Date(stamp).toLocaleDateString(i18n.language);
  return (
    <small
      className={
        remaining <= 0 ? "hostExpired" : days <= 14 ? "hostExpiring" : undefined
      }
    >
      {t(remaining <= 0 ? "expiredDays" : "remainingDays", { date, days })}
    </small>
  );
}

export function HostDetailTelemetry({
  node,
  inboundCount,
}: { node: Node; inboundCount: number }) {
  const { t, i18n } = useTranslation();
  const used = node.traffic_used ?? 0;
  const limit = node.traffic_limit ?? 0;
  return (
    <dl className="hostDetailFacts tabular-nums">
      <div>
        <dt>
          <Activity />
          {t("hostsUI.rate")}
        </dt>
        <dd>
          {node.online ? (
            <>
              <strong className="detailMetricValue">
                {formatRate((node.up_rate ?? 0) + (node.down_rate ?? 0))}
              </strong>
              <div className="detailRateChannels">
                <span title={t("upload")}>
                  <ArrowUp size={13} aria-label={t("upload")} />
                  {formatRate(node.up_rate ?? 0)}
                </span>
                <span title={t("download")}>
                  <ArrowDown size={13} aria-label={t("download")} />
                  {formatRate(node.down_rate ?? 0)}
                </span>
              </div>
              <small>
                {node.connections_unavailable
                  ? t("dashboard.connectionsUnavailable")
                  : t("dashboard.connections", {
                      count: node.active_connections,
                    })}
              </small>
            </>
          ) : (
            <small>{t("offline")}</small>
          )}
        </dd>
      </div>
      <div>
        <dt>
          <Cpu />
          {t("hostDetail.load")}
        </dt>
        <dd>
          {node.online ? (
            <HostResources node={node} />
          ) : (
            <small>{t("offline")}</small>
          )}
        </dd>
      </div>
      <div>
        <dt>
          <Gauge />
          {t("hostDetail.quota")}
        </dt>
        <dd>
          <div className="detailQuotaValue">
            <strong className="detailMetricValue">{bytes(used)}</strong>
            <span>
              {limit > 0 ? `/ ${bytes(limit)}` : `· ${t("unlimited")}`}
            </span>
          </div>
          {limit > 0 && (
            <div className="detailQuotaMeter">
              <TrafficBar
                label={t("hostDetail.quota")}
                value={used}
                max={limit}
                size="sm"
              />
              <small>
                {(used / limit).toLocaleString(i18n.language, {
                  style: "percent",
                  maximumFractionDigits: 1,
                })}
              </small>
            </div>
          )}
          <small>
            {node.reset_day
              ? t("monthly", { day: node.reset_day })
              : t("noMonthlyReset")}
          </small>
        </dd>
      </div>
      <div>
        <dt>
          <CalendarClock />
          {t("hostDetail.billing")}
        </dt>
        <dd>
          <div className="detailBillingLine">
            <Badge className="detailMultiplier" title={t("multiplier")}>
              {(node.traffic_multiplier ?? 1).toLocaleString(i18n.language)}×
            </Badge>
            <span>{t("hostDetail.inboundCount", { count: inboundCount })}</span>
          </div>
          <HostExpiry expires={node.expire_at} />
        </dd>
      </div>
    </dl>
  );
}
