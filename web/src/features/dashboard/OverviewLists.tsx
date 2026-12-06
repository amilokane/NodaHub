import {
  ArrowDown,
  ArrowRight,
  ArrowUp,
  ArrowUpRight,
  Bell,
  CheckCircle2,
  History,
  ListOrdered,
  ShieldAlert,
} from "lucide-react";
import { type ReactNode, useState } from "react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router-dom";
import {
  type Dashboard,
  type DashboardPullLog,
  type NotificationLog,
  type TrafficSummary,
  type User,
  bytes,
} from "../../api";
import { TrafficBar } from "../../components/common";
import { Badge, Card } from "../../components/ui";
import { relativeTime } from "../../relativeTime";
import { MULTI_IP_ALERT_THRESHOLD, detectClientLabel } from "../clientDetect";
import { type Todo, kernelTotals } from "./health";

export type UsageTab = "ranking" | "pulls";
export type HealthTab = "todos" | "alerts";

type RankSource = "periodUser" | "quotaUser" | "periodHost";

function RankingView({
  users,
  summary,
  status,
}: {
  users: User[];
  summary?: TrafficSummary;
  status?: ReactNode;
}) {
  const { t } = useTranslation();
  const [mode, setMode] = useState<RankSource>("periodUser");
  const isPeriod = mode !== "quotaUser";
  const periodTotal =
    (summary?.total_upload ?? 0) + (summary?.total_download ?? 0);

  const entries =
    mode === "periodHost"
      ? (summary?.by_node ?? [])
          .map((row) => ({
            key: `host-${row.node_id}`,
            name: row.node_name || t("charts.hostId", { id: row.node_id }),
            upload: row.upload,
            download: row.download,
            value: row.upload + row.download,
            max: periodTotal,
            to: `/hosts/${row.node_id}`,
            quotaLabel: undefined as string | undefined,
          }))
          .filter((row) => row.value > 0)
      : mode === "periodUser"
        ? (summary?.by_user ?? [])
            .map((row) => ({
              key: `user-${row.user_id}`,
              name: row.username || t("charts.userId", { id: row.user_id }),
              upload: row.upload,
              download: row.download,
              value: row.upload + row.download,
              max: periodTotal,
              to: `/users?user=${row.user_id}`,
              quotaLabel: undefined as string | undefined,
            }))
            .filter((row) => row.value > 0)
        : users.map((user) => ({
            key: `quota-${user.id}`,
            name: user.username,
            upload: user.upload_used ?? 0,
            download: user.download_used ?? 0,
            value: user.traffic_used,
            max: user.traffic_limit,
            to: `/users?user=${user.id}`,
            quotaLabel: user.traffic_limit
              ? bytes(user.traffic_limit)
              : t("unlimited"),
          }));

  const ranked = entries.sort((a, b) => b.value - a.value).slice(0, 6);

  return (
    <div className="usageBody">
      <fieldset
        className="overviewTabs rankSwitch"
        aria-label={t("dashboard.ranking")}
      >
        {(["periodUser", "quotaUser", "periodHost"] as const).map((key) => (
          <button
            type="button"
            key={key}
            aria-pressed={mode === key}
            onClick={() => setMode(key)}
          >
            {t(`dashboard.rankModes.${key}`)}
          </button>
        ))}
      </fieldset>
      {isPeriod && status ? (
        <div className="overviewListEmpty">{status}</div>
      ) : !ranked.length ? (
        <div className="overviewListEmpty">
          <ListOrdered size={15} aria-hidden="true" />
          {t(isPeriod ? "trafficEmpty" : "dashboard.noUsers")}
        </div>
      ) : (
        <ol className="activityList spaciousList">
          {ranked.map((row, idx) => (
            <li key={row.key}>
              <Link className="activityRow rankRow" to={row.to}>
                <span className="rankNumber">
                  {String(idx + 1).padStart(2, "0")}
                </span>
                <div className="rankContent">
                  <div className="rankInfo">
                    <strong>{row.name}</strong>
                    <div className="rankMetaGroup">
                      <span className="rankSplit">
                        <ArrowUp
                          size={10}
                          className="overviewUpload"
                          aria-hidden="true"
                        />
                        {bytes(row.upload)}
                        <ArrowDown
                          size={10}
                          className="overviewDownload"
                          aria-hidden="true"
                        />
                        {bytes(row.download)}
                      </span>
                      <strong className="rankTotalBytes">
                        {bytes(row.value)}
                        {row.quotaLabel && <small> / {row.quotaLabel}</small>}
                      </strong>
                    </div>
                  </div>
                  <TrafficBar
                    size="sm"
                    label={row.name}
                    value={row.value}
                    max={row.max}
                    level={isPeriod ? "normal" : "auto"}
                  />
                </div>
              </Link>
            </li>
          ))}
        </ol>
      )}
    </div>
  );
}

function PullAuditView({ pulls }: { pulls: DashboardPullLog[] }) {
  const { t, i18n } = useTranslation();
  if (!pulls.length) {
    return (
      <div className="overviewListEmpty">
        <History size={15} aria-hidden="true" />
        {t("pullAudit.empty")}
      </div>
    );
  }
  return (
    <ul className="activityList spaciousList">
      {pulls.map((log) => {
        const clientName = detectClientLabel(log.user_agent, t);
        const date = new Date(log.pulled_at * 1000);
        const multiIp = (log.unique_ips_24h ?? 0) >= MULTI_IP_ALERT_THRESHOLD;
        return (
          <li key={log.id}>
            <Link
              to={`/users?audit=${log.user_id}`}
              className="activityRow pullAuditRow"
            >
              <div className="pullMainCol">
                <div className="activityLine">
                  <strong title={log.username}>{log.username}</strong>
                  <Badge>{clientName}</Badge>
                  <span className="pullFormatTag">
                    {log.format || t("hostsUI.unknown")} ·{" "}
                    {t("dashboard.dispatchedNodes", {
                      count: log.endpoint_count ?? 0,
                    })}
                  </span>
                  {multiIp && (
                    <span className="pullWarnBadge">
                      <ShieldAlert size={11} aria-hidden="true" />
                      {t("dashboard.multiIpWarn", {
                        count: log.unique_ips_24h,
                      })}
                    </span>
                  )}
                </div>
                <div className="pullSource">
                  <code title={log.user_agent}>
                    {log.client_ip || t("hostsUI.unknown")}
                  </code>
                  <time
                    dateTime={date.toISOString()}
                    title={date.toLocaleString(i18n.language)}
                  >
                    {relativeTime(date.getTime(), i18n.language)}
                  </time>
                </div>
              </div>
            </Link>
          </li>
        );
      })}
    </ul>
  );
}

export function UsageAuditCard({
  data,
  summary,
  status,
}: {
  data: Dashboard;
  summary?: TrafficSummary;
  status?: ReactNode;
}) {
  const { t } = useTranslation();
  const [tab, setTab] = useState<UsageTab>("ranking");
  const pulls24h = data.pulls_24h ?? 0;
  const pullIps24h = data.pull_ips_24h ?? 0;

  return (
    <Card
      className="overviewPanel operationsPanel"
      aria-labelledby="usage-audit-heading"
    >
      <header className="overviewPanelHeader">
        <h2 id="usage-audit-heading">{t("dashboard.usageAuditTitle")}</h2>
        <fieldset
          className="overviewTabs activityTabs"
          aria-label={t("dashboard.usageAuditTitle")}
        >
          <button
            type="button"
            aria-pressed={tab === "ranking"}
            onClick={() => setTab("ranking")}
          >
            {t("dashboard.trafficRankingTab")}
          </button>
          <button
            type="button"
            aria-pressed={tab === "pulls"}
            onClick={() => setTab("pulls")}
          >
            {t("dashboard.pulls")}
            {pulls24h > 0 && <b className="neutralCount">{pulls24h}</b>}
          </button>
        </fieldset>
      </header>

      <div className="panelBodyGrow">
        {tab === "ranking" ? (
          <RankingView
            users={data.top_users ?? []}
            summary={summary}
            status={status}
          />
        ) : (
          <PullAuditView pulls={data.recent_pulls ?? []} />
        )}
      </div>

      <footer className="panelFooter">
        <span className="panelStatReadout">
          {t("dashboard.pulls24hSummary", {
            pulls: pulls24h,
            ips: pullIps24h,
          })}
        </span>
        <Link className="overviewViewAll" to="/users">
          {t("dashboard.manageUsers")}
          <ArrowRight size={13} aria-hidden="true" />
        </Link>
      </footer>
    </Card>
  );
}

function AllHealthyMatrix({ data }: { data: Dashboard }) {
  const { t } = useTranslation();
  const kernels = kernelTotals(data.nodes ?? []);
  const relaysEnabled = data.relays_enabled ?? 0;
  const checks = [
    {
      id: "hosts",
      label: t("dashboard.healthDomains.hosts"),
      detail: `${data.nodes_online} / ${data.nodes_total}`,
      to: "/hosts",
    },
    {
      id: "kernels",
      label: t("dashboard.healthDomains.kernels"),
      detail: `${kernels.running} / ${kernels.installed}`,
      to: "/hosts?tab=kernels",
    },
    {
      id: "relays",
      label: t("dashboard.healthDomains.relays"),
      detail: `${relaysEnabled} / ${relaysEnabled}`,
      to: "/inbounds?tab=relays",
    },
    {
      id: "certs",
      label: t("dashboard.healthDomains.certsAndQuota"),
      detail: t("dashboard.certificateCount", { count: data.certs_total }),
      to: "/certificates",
    },
  ];
  return (
    <div className="healthClearWrap">
      <div className="healthClearBanner">
        <CheckCircle2 size={15} aria-hidden="true" />
        <span>{t("dashboard.allClear")}</span>
      </div>
      <div className="healthDomainGrid">
        {checks.map((item) => (
          <Link key={item.id} to={item.to} className="healthDomainTile">
            <div className="healthDomainTop">
              <CheckCircle2 size={12} aria-hidden="true" />
              <span>{item.label}</span>
            </div>
            <strong>{item.detail}</strong>
          </Link>
        ))}
      </div>
    </div>
  );
}

function TodoListView({
  data,
  items,
  status,
}: {
  data: Dashboard;
  items: Todo[];
  status?: ReactNode;
}) {
  const { t } = useTranslation();
  return (
    <>
      {status && <div className="overviewListEmpty">{status}</div>}
      {items.length ? (
        <ul className="activityList spaciousList">
          {items.map((item) => (
            <li key={item.id}>
              <Link
                className="activityRow todoRow"
                data-critical={item.critical}
                to={item.to}
              >
                <i className="overviewDot" />
                <div>
                  <strong>{item.name}</strong>
                  <small>{item.reasons.join(t("management.separator"))}</small>
                </div>
                <ArrowUpRight size={14} aria-hidden="true" />
              </Link>
            </li>
          ))}
        </ul>
      ) : (
        !status && <AllHealthyMatrix data={data} />
      )}
    </>
  );
}

function NotificationLogsView({ logs }: { logs: NotificationLog[] }) {
  const { t, i18n } = useTranslation();
  if (!logs.length) {
    return (
      <div className="overviewListEmpty">
        <Bell size={15} aria-hidden="true" />
        <span>{t("dashboard.noNotifications")}</span>
      </div>
    );
  }
  return (
    <ul className="activityList spaciousList">
      {logs.map((item) => {
        const date = new Date(item.created_at * 1000);
        const failed = item.status === "failed";
        return (
          <li key={item.id} className="activityRow notifyEventRow">
            <span
              className="topoStatusDot"
              data-tone={failed ? "critical" : "healthy"}
              aria-hidden="true"
            />
            <div className="notifyEventBody">
              <div className="activityLine">
                <strong>{item.title || item.event_type}</strong>
                {failed && (
                  <span className="pullWarnBadge">
                    {t("dashboard.deliveryFailed")}
                  </span>
                )}
                <time
                  dateTime={date.toISOString()}
                  title={date.toLocaleString(i18n.language)}
                >
                  {relativeTime(date.getTime(), i18n.language)}
                </time>
              </div>
              <small title={item.error || item.message}>
                {failed && item.error ? item.error : item.message}
              </small>
            </div>
          </li>
        );
      })}
    </ul>
  );
}

export function HealthEventsCard({
  data,
  todos,
  tab,
  setTab,
  healthStatus,
}: {
  data: Dashboard;
  todos: Todo[];
  tab: HealthTab;
  setTab: (tab: HealthTab) => void;
  healthStatus?: ReactNode;
}) {
  const { t } = useTranslation();
  const notifications = data.recent_notifications ?? [];

  return (
    <Card
      id="overview-activity"
      className="overviewPanel operationsPanel"
      aria-labelledby="health-events-heading"
      tabIndex={-1}
    >
      <header className="overviewPanelHeader">
        <h2 id="health-events-heading">{t("dashboard.healthEventsTitle")}</h2>
        <fieldset
          className="overviewTabs activityTabs"
          aria-label={t("dashboard.healthEventsTitle")}
        >
          <button
            type="button"
            aria-pressed={tab === "todos"}
            onClick={() => setTab("todos")}
          >
            {t("dashboard.todos")}
            {todos.length > 0 && <b className="todoCount">{todos.length}</b>}
          </button>
          <button
            type="button"
            aria-pressed={tab === "alerts"}
            onClick={() => setTab("alerts")}
          >
            {t("dashboard.alertsStreamTab")}
            {notifications.length > 0 && (
              <b className="neutralCount">{notifications.length}</b>
            )}
          </button>
        </fieldset>
      </header>

      <div className="panelBodyGrow">
        {tab === "todos" ? (
          <TodoListView data={data} items={todos} status={healthStatus} />
        ) : (
          <NotificationLogsView logs={notifications} />
        )}
      </div>

      <footer className="panelFooter">
        <span className="panelStatReadout">
          {todos.length > 0
            ? t("dashboard.needsAttention", { count: todos.length })
            : t("dashboard.systemHealthy")}
        </span>
        <Link className="overviewViewAll" to="/settings?tab=telegram">
          {t("dashboard.telegramSettingsLink")}
          <ArrowRight size={13} aria-hidden="true" />
        </Link>
      </footer>
    </Card>
  );
}
