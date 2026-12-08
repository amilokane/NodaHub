import {
  Activity,
  CalendarPlus,
  DatabaseZap,
  History,
  Pencil,
  ScrollText,
} from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { type TrafficSummary, bytes, useResource } from "../../api";
import { ErrorState, TrafficBar } from "../../components/common";
import { Button, Dialog, Skeleton } from "../../components/ui";
import {
  ChartPlaceholder,
  LegendDot,
  colors,
  directions,
} from "../dashboard/ChartFrame";
import { ProtocolBreakdown, TrafficTrend } from "../dashboard/TrafficCharts";
import type { UserActionsProps } from "./UserActions";
import { Expiry, UserStatus } from "./UserViews";
import "../dashboard/charts.css";
import "./user-details.css";

const periods = ["24h", "7d", "30d"] as const;

function TrafficDetails({ data }: { data: TrafficSummary }) {
  const { t, i18n } = useTranslation();
  const totals = {
    total: data.total_upload + data.total_download,
    upload: data.total_upload,
    download: data.total_download,
  };
  const hosts = data.by_node.filter((node) => node.upload + node.download > 0);
  return (
    <>
      <dl className="userTrafficTotals">
        {(["total", ...directions] as const).map((metric) => (
          <div key={metric}>
            <dt>
              {metric !== "total" && <LegendDot color={colors[metric]} />}
              {t(`charts.${metric}`)}
            </dt>
            <dd
              title={t("exactBytes", {
                n: totals[metric].toLocaleString(i18n.language),
              })}
            >
              {bytes(totals[metric])}
            </dd>
          </div>
        ))}
      </dl>
      {totals.total > 0 ? (
        <>
          <section className="userTrafficTrend">
            <h3>{t("charts.trend")}</h3>
            {data.series.length > 0 ? (
              <TrafficTrend
                metric="total"
                range={data.range}
                series={data.series}
              />
            ) : (
              <p>{t("trafficEmpty")}</p>
            )}
          </section>
          <section>
            <h3>{t("nodeRanking")}</h3>
            <ol className="userTrafficRanking">
              {hosts.map((node) => {
                const name =
                  node.node_name || t("charts.hostId", { id: node.node_id });
                const volume = node.upload + node.download;
                return (
                  <li key={node.node_id}>
                    <div>
                      <span title={name}>{name}</span>
                      <strong>{bytes(volume)}</strong>
                    </div>
                    <TrafficBar
                      value={volume}
                      max={totals.total}
                      size="sm"
                      level="normal"
                      label={name}
                    />
                  </li>
                );
              })}
            </ol>
          </section>
          <section className="trafficCanvas userTrafficProtocols">
            <h3>{t("charts.protocolTab")}</h3>
            <ProtocolBreakdown
              summary={data}
              metric="total"
              total={totals.total}
            />
          </section>
        </>
      ) : (
        <ChartPlaceholder icon={Activity}>{t("trafficEmpty")}</ChartPlaceholder>
      )}
    </>
  );
}

export function UserTrafficDrawer({
  user,
  busy,
  onEdit,
  onQuickChange,
  onAudit,
  onLogs,
  onClose,
}: Pick<
  UserActionsProps,
  "user" | "busy" | "onEdit" | "onQuickChange" | "onAudit" | "onLogs"
> & {
  onClose: () => void;
}) {
  const { t } = useTranslation();
  const [range, setRange] = useState<(typeof periods)[number]>("24h");
  const traffic = useResource<TrafficSummary>(
    `traffic/summary?range=${range}&user_id=${user.id}`,
  );
  return (
    <Dialog
      title={t("userDetails.trafficTitle", { name: user.username })}
      onClose={onClose}
    >
      <div className="userTrafficDrawer">
        <div className="userTrafficSummary">
          <dl className="userTrafficAccount">
            <div>
              <dt>{t("userDetails.accountStatus", "Account status")}</dt>
              <dd>
                <UserStatus user={user} />
              </dd>
            </div>
            <div>
              <dt>{t("quota")}</dt>
              <dd>
                <strong>{bytes(user.traffic_used)}</strong> /{" "}
                {user.traffic_limit > 0
                  ? bytes(user.traffic_limit)
                  : t("unlimited")}
                <TrafficBar
                  size="sm"
                  value={user.traffic_used}
                  max={user.traffic_limit}
                  label={t("quota")}
                />
              </dd>
            </div>
            <div>
              <dt>{t("usersUI.display.expiry")}</dt>
              <dd>
                <Expiry seconds={user.expire_at} countdown />
              </dd>
            </div>
          </dl>
          <div className="row wrap userTrafficQuickActions">
            <Button
              className="sm"
              disabled={busy}
              onClick={() => onQuickChange(user, "plus30")}
            >
              <CalendarPlus size={14} aria-hidden="true" />
              {t("usersUI.actions.renew", { term: t("usersUI.form.plus30") })}
            </Button>
            <Button
              className="sm"
              disabled={busy}
              onClick={() => onQuickChange(user, "capacity")}
            >
              <DatabaseZap size={14} aria-hidden="true" />
              {t("usersUI.actions.capacity")}
            </Button>
            <Button className="sm" disabled={busy} onClick={() => onEdit(user)}>
              <Pencil size={14} aria-hidden="true" />
              {t("usersUI.actions.edit")}
            </Button>
            <Button className="sm" onClick={() => onAudit(user)}>
              <History size={14} aria-hidden="true" />
              {t("usersUI.actions.audit")}
            </Button>
            <Button className="sm" onClick={() => onLogs(user)}>
              <ScrollText size={14} aria-hidden="true" />
              {t("usersUI.actions.logs")}
            </Button>
          </div>
        </div>
        <fieldset className="segmented" aria-label={t("dashboard.range")}>
          {periods.map((period) => (
            <button
              type="button"
              key={period}
              aria-pressed={range === period}
              onClick={() => setRange(period)}
            >
              {t(period)}
            </button>
          ))}
        </fieldset>
        {traffic.error ? (
          <ErrorState error={traffic.error} retry={traffic.refetch} />
        ) : traffic.data ? (
          <TrafficDetails data={traffic.data} />
        ) : (
          <Skeleton />
        )}
      </div>
    </Dialog>
  );
}
