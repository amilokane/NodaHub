import { useQuery } from "@tanstack/react-query";
import { History, ScrollText } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { type SubPullHistory, type User, api } from "../../api";
import { ErrorState } from "../../components/common";
import { Badge, Button, Dialog, Skeleton } from "../../components/ui";
import { MULTI_IP_ALERT_THRESHOLD, detectClientLabel } from "../clientDetect";
import "../../components/common/management.css";
import "./pull-audit.css";

export default function UserPullLogsModal({
  user,
  onOpenLogs,
  onClose,
}: { user: User; onOpenLogs?: (user: User) => void; onClose: () => void }) {
  const { t, i18n } = useTranslation();
  const [range, setRange] = useState<SubPullHistory["range"]>("24h");
  const history = useQuery({
    queryKey: ["users", user.id, "pull-logs", range],
    queryFn: () =>
      api<SubPullHistory>(
        `users/${user.id}/pull-logs?range=${range}&limit=100`,
      ),
  });
  const data = history.data;
  const date = new Intl.DateTimeFormat(i18n.language, {
    dateStyle: "short",
    timeStyle: "medium",
  });
  return (
    <Dialog title={t("pullAudit.title")} onClose={onClose}>
      <div className="pullAudit">
        <header className="row spread wrap">
          <strong>{user.username}</strong>
          <div className="row wrap">
            {onOpenLogs && (
              <Button className="subtle sm" onClick={() => onOpenLogs(user)}>
                <ScrollText size={14} aria-hidden="true" />
                {t("usersUI.logs.viewFullLogs")}
              </Button>
            )}
            <fieldset className="segmented" aria-label={t("pullAudit.range")}>
              {(["24h", "7d"] as const).map((period) => (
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
          </div>
        </header>
        {history.error ? (
          <ErrorState error={history.error} retry={history.refetch} />
        ) : !data ? (
          <Skeleton />
        ) : (
          <>
            <dl className="pullAuditStats">
              <div>
                <dt>{t("pullAudit.total")}</dt>
                <dd>{data.total_pulls.toLocaleString(i18n.language)}</dd>
              </div>
              <div>
                <dt>{t("pullAudit.unique")}</dt>
                <dd>{data.unique_ips.toLocaleString(i18n.language)}</dd>
              </div>
            </dl>
            {data.unique_ips >= MULTI_IP_ALERT_THRESHOLD && (
              <p className="pullAuditHint">{t("pullAudit.sharingHint")}</p>
            )}
            {data.logs.length ? (
              <div className="managementTableWrap pullAuditTableWrap">
                <table
                  className="managementTable pullAuditTable"
                  aria-label={t("pullAudit.title")}
                >
                  <thead>
                    <tr>
                      <th scope="col">{t("pullAudit.time")}</th>
                      <th scope="col">{t("pullAudit.ip")}</th>
                      <th scope="col">{t("pullAudit.format")}</th>
                      <th scope="col">{t("pullAudit.endpoints")}</th>
                      <th scope="col">{t("pullAudit.client", "Client")}</th>
                    </tr>
                  </thead>
                  <tbody>
                    {data.logs.map((log) => (
                      <tr key={log.id}>
                        <td>{date.format(log.pulled_at * 1000)}</td>
                        <td className="pullAuditIP">
                          {log.client_ip || t("hostsUI.unknown")}
                        </td>
                        <td>
                          <Badge>{log.format}</Badge>
                        </td>
                        <td>{log.endpoint_count}</td>
                        <td className="pullAuditUA">
                          <Badge title={log.user_agent || undefined}>
                            {detectClientLabel(log.user_agent, t)}
                          </Badge>
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            ) : (
              <div className="pullAuditEmpty">
                <History size={21} aria-hidden="true" />
                <p>{t("pullAudit.empty")}</p>
              </div>
            )}
          </>
        )}
      </div>
    </Dialog>
  );
}
