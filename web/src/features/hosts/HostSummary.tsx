import { useTranslation } from "react-i18next";
import { Link } from "react-router-dom";
import { type Node, bytes } from "../../api";
import { TrafficBar } from "../../components/common";
import { Badge } from "../../components/ui";
import { formatRate } from "../dashboard/OverviewStats";

export function HostIdentity({
  node,
  wideLink = false,
}: { node: Node; wideLink?: boolean }) {
  const { t } = useTranslation();
  return (
    <div className="hostIdentity">
      <span
        role="img"
        aria-label={t(node.online ? "online" : "offline")}
        title={t(node.online ? "online" : "offline")}
        className={node.online ? "statusDot isOnline" : "statusDot"}
      />
      <Link
        to={`/hosts/${node.id}`}
        title={node.name}
        className={wideLink ? "hostName hostCardLink" : "hostName"}
      >
        <span>{node.name}</span>
      </Link>
      {!!node.tags?.length && (
        <Badge className="hostTag" title={node.tags[0]}>
          {node.tags[0]}
        </Badge>
      )}
      {node.tags?.length > 1 && (
        <small
          className="hostExtraTags"
          title={node.tags.slice(1).join(t("management.separator"))}
        >
          {t("hostViews.moreTags", { count: node.tags.length - 1 })}
        </small>
      )}
    </div>
  );
}

export function HostMetadata({ node }: { node: Node }) {
  const { t, i18n } = useTranslation();
  const platform = [node.os, node.arch].filter(Boolean).join("/");
  const version = node.agent_version?.replace(/^v/i, "");
  const agent =
    version && platform
      ? t("hostViews.agentPlatform", { version, platform })
      : version || platform;
  const fields = [node.host];
  if (!node.online && !node.last_seen_at) {
    fields.push(t("hostsUI.neverConnected"));
  } else {
    if (!node.online) fields.push(t("offline"));
    if (agent) fields.push(agent);
    if (node.online && node.uptime_sec > 0) {
      const seconds = node.uptime_sec;
      const [unit, divisor] =
        seconds >= 86400
          ? (["day", 86400] as const)
          : seconds >= 3600
            ? (["hour", 3600] as const)
            : seconds >= 60
              ? (["minute", 60] as const)
              : (["second", 1] as const);
      fields.push(
        new Intl.NumberFormat(i18n.language, {
          style: "unit",
          unit,
          unitDisplay: "narrow",
        }).format(Math.floor(seconds / divisor)),
      );
    }
  }
  const description = fields.filter(Boolean).join(t("management.separator"));
  return (
    <small className="hostMetadata" title={description}>
      {description}
    </small>
  );
}

export function AgentInfo({ node }: { node: Node }) {
  const { t } = useTranslation();
  const version = node.agent_version?.trim().replace(/^v/i, "");
  const platform = [node.os, node.arch].filter(Boolean).join("/");
  const info = [version && t("hostsUI.agentVersion", { version }), platform]
    .filter(Boolean)
    .join(" · ");
  return (
    <small>
      {info ||
        t(
          node.last_seen_at || node.online
            ? "hostsUI.unknown"
            : "hostsUI.neverConnected",
        )}
    </small>
  );
}

function loadValues(node: Node) {
  return {
    cpu:
      node.online && Number.isFinite(node.cpu_percent)
        ? node.cpu_percent / 100
        : null,
    memory:
      node.online && node.mem_total > 0 ? node.mem_used / node.mem_total : null,
    disk:
      node.online && node.disk_total > 0
        ? node.disk_used / node.disk_total
        : null,
  };
}

export function HostRate({
  node,
  showLoad = true,
}: { node: Node; showLoad?: boolean }) {
  const { t, i18n } = useTranslation();
  if (!node.online) return <small>{t("hostsUI.unknown")}</small>;
  const { cpu, memory } = loadValues(node);
  const fmt = new Intl.NumberFormat(i18n.language, {
    style: "percent",
    maximumFractionDigits: 1,
  });
  return (
    <div className="hostCell tabular-nums">
      <strong>{formatRate((node.up_rate ?? 0) + (node.down_rate ?? 0))}</strong>
      <small>
        {t("dashboard.connections", { count: node.active_connections ?? 0 })}
      </small>
      {showLoad && (
        <small>
          {t("hostsUI.load", {
            cpu: cpu === null ? t("hostsUI.unknown") : fmt.format(cpu),
            memory: memory === null ? t("hostsUI.unknown") : fmt.format(memory),
          })}
        </small>
      )}
    </div>
  );
}

export function HostLoad({ node }: { node: Node }) {
  const { t, i18n } = useTranslation();
  const values = loadValues(node);
  const fmt = new Intl.NumberFormat(i18n.language, {
    style: "percent",
    maximumFractionDigits: 1,
  });
  return (
    <div className="hostLoad">
      {(["cpu", "memory", "disk"] as const).map((metric) => {
        const value = values[metric];
        const label = t(metric);
        return (
          <div
            className="hostMeter"
            key={metric}
            data-level={
              value !== null && value >= 0.85
                ? "critical"
                : value !== null && value >= 0.65
                  ? "warning"
                  : "normal"
            }
          >
            <span>{label}</span>
            <span>
              {value === null ? t("hostsUI.unknown") : fmt.format(value)}
            </span>
            <TrafficBar label={label} value={value ?? 0} max={1} />
          </div>
        );
      })}
    </div>
  );
}

export function HostTraffic({
  node,
  showRate = false,
}: { node: Node; showRate?: boolean }) {
  const { t } = useTranslation();
  const used = node.traffic_used ?? 0;
  const limit = node.traffic_limit ?? 0;
  const fraction = limit > 0 ? used / limit : 0;
  const quota =
    limit > 0
      ? t("hostViews.quota", { used: bytes(used), limit: bytes(limit) })
      : t("hostViews.noLimit", { used: bytes(used) });
  return (
    <div
      className="hostMeter hostTraffic"
      data-level={
        fraction >= 0.9 ? "critical" : fraction >= 0.7 ? "warning" : "normal"
      }
    >
      <span title={quota}>{quota}</span>
      {showRate && (
        <small>
          {node.online
            ? t("hostViews.rates", {
                up: bytes(node.up_rate ?? 0),
                down: bytes(node.down_rate ?? 0),
              })
            : t("offline")}
        </small>
      )}
      <TrafficBar label={t("quota")} value={limit > 0 ? used : 0} max={limit} />
    </div>
  );
}

export function HostBilling({ node }: { node: Node }) {
  const { t, i18n } = useTranslation();
  const stamp = Date.parse(node.expire_at ?? "");
  let expiry = t("never");
  let tone = "";
  if (Number.isFinite(stamp)) {
    const remaining = stamp - Date.now();
    const days = Math.ceil(remaining / 86_400_000);
    const date = new Date(stamp).toLocaleDateString(i18n.language);
    if (remaining <= 0) {
      tone = "hostExpired";
      expiry = t("hostsUI.expired", { date });
    } else if (days <= 14) {
      tone = "hostExpiring";
      expiry = t("remainingDays", { date, days });
    } else {
      expiry = t("hostsUI.expiry", { date });
    }
  }
  return (
    <div className="hostCell">
      <strong>
        {t("hostsUI.multiplier", {
          value: (node.traffic_multiplier ?? 1).toLocaleString(i18n.language),
        })}
      </strong>
      <small>
        {t("hostsUI.billingLine", {
          count: node.inbound_count ?? 0,
          day: node.reset_day,
        })}
      </small>
      <small className={tone}>{expiry}</small>
    </div>
  );
}
